# SimBind

Take your control mappings from one simulator to another.

The first version is a Windows CLI written in Go. It lists game controllers through DirectInput and keyboards and mice through Windows Raw Input. It can monitor all three types of input continuously or capture one input at a time. Game controllers report axes, buttons, and point-of-view (POV) hats. Pedals and triggers usually appear as axes. The G920 shifter positions still need hardware testing.

## Run SimBind

Install Go 1.27.4 or later and open PowerShell in the project directory.

```powershell
go run . list
go run . watch
```

The `list` command numbers game controllers, keyboards, and mice separately. Windows can report multiple keyboard or mouse interfaces for one physical device and can give them generic names. To use `watch` with multiple game controllers connected, use the number in the **Game controllers** section. This example selects game controller 2.

```powershell
go run . watch 2
```

### Monitor continuously

```powershell
go run . watch controller 2
go run . watch controller 1 2
go run . watch controller 1 keyboard mouse
go run . watch keyboard
go run . watch mouse
go run . watch mouse-axis
```

`watch controller 2` also works as `watch 2`. Pass several controller numbers or combine controller numbers with `keyboard` and `mouse` to monitor them in one session. SimBind labels changes with their source when you select several. `watch keyboard` reports presses and releases. `watch mouse` reports button changes, scroll directions, and pointer movement inside the terminal. `watch mouse-axis` shows pointer movement only, measured in terminal cells. Press Ctrl+C to stop. If keyboard monitoring is off, Esc also stops mouse monitoring.

Press Ctrl+C to stop monitoring. Run `go build -o simbind.exe .` to build a local executable.

Button numbers start at 1 on each controller. The monitor leaves out generic driver labels such as `Button 7` and shows descriptive labels such as `Cross` when available.

### Capture one input

```powershell
go run . capture keyboard
go run . capture mouse
go run . capture mouse-axis
go run . capture controller 2
go run . capture controller 1 2
go run . capture controller 1 keyboard mouse
```

`keyboard` captures a single key press. `mouse` captures a button press or scroll direction inside the terminal. `mouse-axis` identifies horizontal or vertical movement from the pointer's position in the terminal. SimBind waits for all selected sources, prints the first matching input it sees, and returns to the prompt. Press Ctrl+C to cancel. If keyboard capture is off, Esc also cancels mouse capture.

Windows supplies device names for `list` and key names for `watch` and `capture`. Keyboard results include the virtual-key code and scan code. Windows delivers terminal input through a shared console input buffer, so keyboard and mouse events cannot be associated with a specific physical device. [Windows console input events](https://learn.microsoft.com/en-us/windows/console/reading-input-buffer-events)

For controller capture, use the numbers from **Game controllers** when several are connected. A button or POV must become active, and an axis must move 10% of its full travel from the position recorded at the start of capture. When a trigger reports both an axis and a button, select `-kind axis` for an analog action or `-kind digital` for a button action. The filter applies to game controllers, for example `go run . capture controller -kind axis 1 2`.

### Axis sensitivity

By default, `watch` reports an axis value when it differs from the last reported value by at least 10% of the axis's full travel. Slow movements still appear once they reach the threshold. The filter applies across the full range of the wheel and pedals. The monitor reports every detected button and POV change. It waits 100 ms for the first readings to settle before showing the initial state.

Increase the threshold if an axis still jitters while the controller is stationary. Use `0` to report every detected change. If you need to select a controller, place its number after the option.

```powershell
go run . watch -axis-threshold 15
go run . watch -axis-threshold 0 2
```

If DirectInput does not report an axis range, the monitor displays a message and reports every detected change for that axis.

## Test with a Logitech G920

1. Open `joy.cpl` from the Windows Run dialog. Confirm that the G920 appears and compare it with the output of `go run . list`.
2. While `watch` is running, turn the wheel and press the accelerator, brake, and clutch one at a time. Note which axis changes for each movement.
3. Test the buttons, shift paddles, and every D-pad direction. If a shifter is connected, test every gear position, including reverse. Check the output as you release each control.
4. Repeat with other controllers and compare the devices and input readings with `joy.cpl`.

The axis values come from DirectInput. POV angles increase clockwise from the up position. Quick changes can occur between readings, which are taken every 10 ms. DirectInput can report both triggers on Xbox controllers as a single axis. After reconnecting or swapping a controller, run `list` and restart `watch`. [Microsoft documentation](https://learn.microsoft.com/en-us/windows/win32/xinput/xinput-and-directinput)

## Architecture

SimBind has one Go module.

- `main` is the CLI. It parses commands and flags, calls the input package, and formats the results for the terminal.
- `internal/input` discovers devices and reads Windows input. `List` returns the available devices, `Watch` delivers structured events through a callback, and `Capture` returns the first matching event.
- `internal/config` defines the game configuration snapshots, backup workflow, and shared binding contract. A game adapter can decode a snapshot into actions with a list of alternative inputs per action.

The CLI depends on `internal/input`. Game controllers are read through DirectInput. Keyboard and mouse monitoring and capture currently read from the active Windows console.

The binding contract covers driving, transmission, ignition, indicators, wipers, lighting, and other cockpit and racing controls. Commands with different effects have separate action IDs, such as cycling the wipers and selecting a specific stage. For each alternative input, an adapter can describe the device, control, modifiers, activation, and axis settings. Source files remain available in the snapshot, including expressions and commands that the adapter cannot translate. Each adapter determines which actions it can import.

## Development and testing

The source code and automated tests were generated with AI. The project maintainer defines the requirements and manually tests the software on Windows with real hardware, including a Logitech G920, a gamepad, a keyboard, and a mouse. The maintainer uses those results to guide changes.

## Next steps

- Read and generate configuration files for Euro Truck Simulator 2 and BeamNG.drive.
