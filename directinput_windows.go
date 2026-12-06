package main

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"syscall"
	"unsafe"
)

const (
	directInputVersion  = 0x0800
	deviceClassGameCtrl = 4
	attachedOnly        = 1
	enumContinue        = 1
	nonexclusive        = 0x02
	background          = 0x08
	axisObject          = 0x03
	buttonObject        = 0x0c
	povObject           = 0x10
	outputObject        = 0x10000000
	objectIDMask        = 0x00ffffff
	absoluteAxisMode    = 1
	propertyByOffset    = 1
	propertyRange       = 4 // DIPROP_RANGE is passed as a pointer-sized identifier.
	unboundedRangeMin   = -1 << 31
	unboundedRangeMax   = 1<<31 - 1
	inputLost           = 0x8007001e // DIERR_INPUTLOST
	notAcquired         = 0x8007000c // DIERR_NOTACQUIRED
	popupWindow         = 0x80000000 // WS_POPUP
	slotSize            = 4
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")

	getModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	getSystemDirectory = kernel32.NewProc("GetSystemDirectoryW")
	createWindow       = user32.NewProc("CreateWindowExW")
	destroyWindow      = user32.NewProc("DestroyWindow")

	iidDirectInput8W = syscall.GUID{
		Data1: 0xbf798031, Data2: 0x483a, Data3: 0x4da2,
		Data4: [8]byte{0xaa, 0x99, 0x5d, 0x64, 0xed, 0x36, 0x97, 0x00},
	}
	deviceCallback = syscall.NewCallback(collectController)
	objectCallback = syscall.NewCallback(collectControl)

	genericButtonName = regexp.MustCompile(`(?i)^\s*(?:button\s*#?\s*)?[0-9]+\s*$`)
)

// The COM vtable entries and Unicode structures follow the Windows SDK dinput.h.
type inputInterface struct {
	methods *struct {
		_, _         uintptr // QueryInterface, AddRef
		release      uintptr
		createDevice uintptr
		enumDevices  uintptr
	}
}

type inputDevice struct {
	methods *struct {
		_, _                               uintptr // QueryInterface, AddRef
		release                            uintptr
		_                                  uintptr // GetCapabilities
		enumObjects                        uintptr
		getProperty                        uintptr
		_                                  uintptr // SetProperty
		acquire, unacquire, getDeviceState uintptr
		_                                  uintptr // GetDeviceData
		setDataFormat                      uintptr
		_                                  uintptr // SetEventNotification
		setCooperativeLevel                uintptr
		_                                  [11]uintptr // GetObjectInfo through Escape
		poll                               uintptr
	}
}

type deviceInstance struct {
	size         uint32
	instance     syscall.GUID
	product      syscall.GUID
	deviceType   uint32
	instanceName [260]uint16
	productName  [260]uint16
}

type deviceObject struct {
	size       uint32
	guid       syscall.GUID
	offset     uint32
	objectType uint32
	flags      uint32
	name       [260]uint16
}

type objectFormat struct {
	guid     *syscall.GUID
	offset   uint32
	objectID uint32
	flags    uint32
}

type dataFormat struct {
	size, objectSize, flags, dataSize, objectCount uint32
	objects                                        *objectFormat
}

type directInput struct {
	dll      *syscall.DLL
	api      *inputInterface
	instance uintptr
}

type propertyHeader struct {
	size, headerSize, object, how uint32
}

type rangeProperty struct {
	header propertyHeader
	min    int32
	max    int32
}

type controller struct {
	id   syscall.GUID
	name string
}

func applicationModule() (uintptr, error) {
	instance, _, err := getModuleHandle.Call(0)
	if instance == 0 {
		return 0, fmt.Errorf("could not get the SimBind module handle (%w)", err)
	}
	return instance, nil
}

func openDirectInput() (*directInput, error) {
	instance, err := applicationModule()
	if err != nil {
		return nil, err
	}
	var directory [260]uint16
	size, _, err := getSystemDirectory.Call(uintptr(unsafe.Pointer(&directory[0])), uintptr(len(directory)))
	if size == 0 {
		return nil, fmt.Errorf("could not locate the Windows system directory (%w)", err)
	}
	if size >= uintptr(len(directory)) {
		return nil, fmt.Errorf("the Windows system directory path is too long")
	}
	dll, err := syscall.LoadDLL(filepath.Join(syscall.UTF16ToString(directory[:size]), "dinput8.dll"))
	if err != nil {
		return nil, fmt.Errorf("could not load DirectInput (%w)", err)
	}
	create, err := dll.FindProc("DirectInput8Create")
	if err != nil {
		dll.Release()
		return nil, err
	}
	var api *inputInterface
	result, _, _ := create.Call(instance, directInputVersion, uintptr(unsafe.Pointer(&iidDirectInput8W)), uintptr(unsafe.Pointer(&api)), 0)
	if err := checkResult("DirectInput8Create", result); err != nil {
		dll.Release()
		return nil, err
	}
	return &directInput{dll: dll, api: api, instance: instance}, nil
}

func (input *directInput) close() {
	syscall.SyscallN(input.api.methods.release, uintptr(unsafe.Pointer(input.api)))
	input.dll.Release()
}

func (input *directInput) controllers() ([]controller, error) {
	var devices []controller
	// DirectInput passes this address back to Go during the synchronous callback.
	var pin runtime.Pinner
	pin.Pin(&devices)
	defer pin.Unpin()
	result, _, _ := syscall.SyscallN(input.api.methods.enumDevices, uintptr(unsafe.Pointer(input.api)),
		deviceClassGameCtrl, deviceCallback, uintptr(unsafe.Pointer(&devices)), attachedOnly)
	if err := checkResult("EnumDevices", result); err != nil {
		return nil, err
	}
	slices.SortFunc(devices, func(a, b controller) int {
		if byName := cmp.Compare(a.name, b.name); byName != 0 {
			return byName
		}
		return cmp.Compare(fmt.Sprint(a.id), fmt.Sprint(b.id))
	})
	return devices, nil
}

func collectController(info *deviceInstance, devices *[]controller) uintptr {
	name := syscall.UTF16ToString(info.instanceName[:])
	if name == "" {
		name = syscall.UTF16ToString(info.productName[:])
	}
	if name == "" {
		name = "Unnamed controller"
	}
	*devices = append(*devices, controller{id: info.instance, name: name})
	return enumContinue
}

func createInputWindow(instance uintptr) (uintptr, error) {
	// DirectInput requires a top-level window owned by the process, even for background access.
	class, _ := syscall.UTF16PtrFromString("STATIC")
	window, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, popupWindow,
		0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		return 0, fmt.Errorf("could not create the DirectInput window (%w)", err)
	}
	return window, nil
}

func (input *directInput) openController(id syscall.GUID, window uintptr) (*inputDevice, []control, error) {
	var device *inputDevice
	result, _, _ := syscall.SyscallN(input.api.methods.createDevice, uintptr(unsafe.Pointer(input.api)),
		uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&device)), 0)
	if err := checkResult("CreateDevice", result); err != nil {
		return nil, nil, err
	}
	controls, err := device.configure(window)
	if err != nil {
		device.close()
		return nil, nil, err
	}
	return device, controls, nil
}

func (device *inputDevice) configure(window uintptr) ([]control, error) {
	var controls []control
	var pin runtime.Pinner
	pin.Pin(&controls)
	defer pin.Unpin()
	result, _, _ := syscall.SyscallN(device.methods.enumObjects, uintptr(unsafe.Pointer(device)),
		objectCallback, uintptr(unsafe.Pointer(&controls)), axisObject|buttonObject|povObject)
	if err := checkResult("EnumObjects", result); err != nil {
		return nil, err
	}
	if len(controls) == 0 {
		return nil, fmt.Errorf("the controller reports no axes, buttons, or POV hats")
	}
	objects := make([]objectFormat, len(controls))
	for index, control := range controls {
		// Axes and POVs need 32-bit alignment. Buttons use the first byte of their slot.
		objects[index] = objectFormat{offset: uint32(index * slotSize), objectID: control.id}
	}
	format := dataFormat{
		size: uint32(unsafe.Sizeof(dataFormat{})), objectSize: uint32(unsafe.Sizeof(objectFormat{})),
		flags: absoluteAxisMode, dataSize: uint32(len(objects) * slotSize),
		objectCount: uint32(len(objects)), objects: &objects[0],
	}
	result, _, _ = syscall.SyscallN(device.methods.setDataFormat, uintptr(unsafe.Pointer(device)), uintptr(unsafe.Pointer(&format)))
	if err := checkResult("SetDataFormat", result); err != nil {
		return nil, err
	}
	result, _, _ = syscall.SyscallN(device.methods.setCooperativeLevel, uintptr(unsafe.Pointer(device)), window, nonexclusive|background)
	if err := checkResult("SetCooperativeLevel", result); err != nil {
		return nil, err
	}
	return controls, device.acquire()
}

func (device *inputDevice) acquire() error {
	result, _, _ := syscall.SyscallN(device.methods.acquire, uintptr(unsafe.Pointer(device)))
	return checkResult("Acquire", result)
}

func (device *inputDevice) axisSpan(offset int) int64 {
	limits := rangeProperty{header: propertyHeader{
		size: uint32(unsafe.Sizeof(rangeProperty{})), headerSize: uint32(unsafe.Sizeof(propertyHeader{})),
		object: uint32(offset), how: propertyByOffset,
	}}
	result, _, _ := syscall.SyscallN(device.methods.getProperty, uintptr(unsafe.Pointer(device)),
		propertyRange, uintptr(unsafe.Pointer(&limits)))
	if uint32(result) != 0 || limits.min == unboundedRangeMin || limits.max == unboundedRangeMax || limits.min >= limits.max {
		return 0
	}
	return int64(limits.max) - int64(limits.min)
}

func (device *inputDevice) close() {
	syscall.SyscallN(device.methods.unacquire, uintptr(unsafe.Pointer(device)))
	syscall.SyscallN(device.methods.release, uintptr(unsafe.Pointer(device)))
}

func (device *inputDevice) read(state []byte) error {
	err := device.readState(state)
	if status, ok := err.(directInputError); ok && (status.code == inputLost || status.code == notAcquired) {
		if err := device.acquire(); err != nil {
			return err
		}
		return device.readState(state)
	}
	return err
}

func (device *inputDevice) readState(state []byte) error {
	result, _, _ := syscall.SyscallN(device.methods.poll, uintptr(unsafe.Pointer(device)))
	if err := checkResult("Poll", result); err != nil {
		return err
	}
	result, _, _ = syscall.SyscallN(device.methods.getDeviceState, uintptr(unsafe.Pointer(device)),
		uintptr(len(state)), uintptr(unsafe.Pointer(&state[0])))
	return checkResult("GetDeviceState", result)
}

type directInputError struct {
	operation string
	code      uint32
}

func (err directInputError) Error() string {
	return fmt.Sprintf("%s failed (DirectInput 0x%08X)", err.operation, err.code)
}

func checkResult(operation string, result uintptr) error {
	if int32(result) < 0 {
		return directInputError{operation: operation, code: uint32(result)}
	}
	return nil
}

type control struct {
	id   uint32
	name string
}

func collectControl(info *deviceObject, controls *[]control) uintptr {
	if info.objectType&outputObject == 0 && info.objectType&(axisObject|buttonObject|povObject) != 0 {
		*controls = append(*controls, control{id: info.objectType & objectIDMask, name: syscall.UTF16ToString(info.name[:])})
	}
	return enumContinue
}

func (control control) label() string {
	kind := "Axis"
	name := control.name
	switch {
	case control.id&buttonObject != 0:
		kind = "Button"
		// Drivers may number generic button labels from zero.
		if genericButtonName.MatchString(name) {
			name = ""
		}
	case control.id&povObject != 0:
		kind = "POV"
	}
	number := (control.id >> 8) + 1
	if name == "" {
		return fmt.Sprintf("%s %d", kind, number)
	}
	return fmt.Sprintf("%s %d (%s)", kind, number, name)
}

func (control control) value(slot []byte) int32 {
	switch {
	case control.id&buttonObject != 0:
		return int32(slot[0] >> 7)
	case control.id&povObject != 0:
		// Drivers can report either 0x0000ffff or 0xffffffff for a centered POV.
		if binary.LittleEndian.Uint16(slot) == 0xffff {
			return -1
		}
	}
	return int32(binary.LittleEndian.Uint32(slot))
}

func (control control) display(value int32) string {
	switch {
	case control.id&buttonObject != 0:
		return buttonState(value != 0)
	case control.id&povObject != 0:
		if value == -1 {
			return "centered"
		}
		return fmt.Sprintf("%.2f°", float64(value)/100)
	default:
		return fmt.Sprint(value)
	}
}
