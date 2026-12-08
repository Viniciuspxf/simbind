package config

import "github.com/Viniciuspxf/simbind/internal/input"

// ActionID identifies the same command across game adapters.
type ActionID string

const (
	ActionSteering           ActionID = "steering"
	ActionThrottle           ActionID = "throttle"
	ActionBrake              ActionID = "brake"
	ActionClutch             ActionID = "clutch"
	ActionHandbrake          ActionID = "handbrake"
	ActionParkingBrakeHold   ActionID = "parking_brake_hold"
	ActionParkingBrakeToggle ActionID = "parking_brake_toggle"
	ActionShiftUp            ActionID = "shift_up"
	ActionShiftDown          ActionID = "shift_down"
	ActionSelectGear         ActionID = "select_gear"
	ActionSelectNeutral      ActionID = "select_neutral"
	ActionSelectReverse      ActionID = "select_reverse"
	ActionSelectDrive        ActionID = "select_drive"
	ActionGearRangeToggle    ActionID = "gear_range_toggle"
	ActionGearSplitterToggle ActionID = "gear_splitter_toggle"
	ActionGearRangeSet       ActionID = "gear_range_set"
	ActionGearSplitterSet    ActionID = "gear_splitter_set"

	ActionEngineToggle   ActionID = "engine_toggle"
	ActionIgnitionToggle ActionID = "ignition_toggle"
	ActionIgnitionOn     ActionID = "ignition_on"
	ActionIgnitionOff    ActionID = "ignition_off"
	ActionStarter        ActionID = "starter"

	ActionTurnSignalLeft     ActionID = "turn_signal_left"
	ActionTurnSignalRight    ActionID = "turn_signal_right"
	ActionHazardLightsToggle ActionID = "hazard_lights_toggle"
	ActionWiperCycle         ActionID = "wiper_cycle"
	ActionWiperPrevious      ActionID = "wiper_previous"
	ActionWiperSetStage      ActionID = "wiper_set_stage"
	ActionHeadlightsToggle   ActionID = "headlights_toggle"
	ActionHeadlightsCycle    ActionID = "headlights_cycle"
	ActionHeadlightsOff      ActionID = "headlights_off"
	ActionHeadlightsOn       ActionID = "headlights_on"
	ActionPositionLights     ActionID = "position_lights"
	ActionHighBeamsToggle    ActionID = "high_beams_toggle"
	ActionHeadlightsFlash    ActionID = "headlights_flash"
	ActionRainLightsToggle   ActionID = "rain_lights_toggle"
	ActionFogLightsToggle    ActionID = "fog_lights_toggle"
	ActionBeaconToggle       ActionID = "beacon_toggle"
	ActionCabinLightsToggle  ActionID = "cabin_lights_toggle"
	ActionHorn               ActionID = "horn"
	ActionAirHorn            ActionID = "air_horn"

	ActionCruiseControlSet        ActionID = "cruise_control_set"
	ActionCruiseControlToggle     ActionID = "cruise_control_toggle"
	ActionCruiseControlResume     ActionID = "cruise_control_resume"
	ActionCruiseControlCancel     ActionID = "cruise_control_cancel"
	ActionCruiseSpeedIncrease     ActionID = "cruise_speed_increase"
	ActionCruiseSpeedDecrease     ActionID = "cruise_speed_decrease"
	ActionCouplerToggle           ActionID = "coupler_toggle"
	ActionCouplerConnect          ActionID = "coupler_connect"
	ActionCouplerDisconnect       ActionID = "coupler_disconnect"
	ActionTrailerBrake            ActionID = "trailer_brake"
	ActionEngineBrake             ActionID = "engine_brake"
	ActionEngineBrakeToggle       ActionID = "engine_brake_toggle"
	ActionEngineBrakeIncrease     ActionID = "engine_brake_increase"
	ActionEngineBrakeDecrease     ActionID = "engine_brake_decrease"
	ActionRetarderIncrease        ActionID = "retarder_increase"
	ActionRetarderDecrease        ActionID = "retarder_decrease"
	ActionRetarderSetStage        ActionID = "retarder_set_stage"
	ActionPitLimiterToggle        ActionID = "pit_limiter_toggle"
	ActionTractionControlIncrease ActionID = "traction_control_increase"
	ActionTractionControlDecrease ActionID = "traction_control_decrease"
	ActionABSIncrease             ActionID = "abs_increase"
	ActionABSDecrease             ActionID = "abs_decrease"
	ActionBrakeBiasIncrease       ActionID = "brake_bias_increase"
	ActionBrakeBiasDecrease       ActionID = "brake_bias_decrease"
	ActionDRS                     ActionID = "drs"
	ActionKERS                    ActionID = "kers"

	ActionCycleCamera               ActionID = "cycle_camera"
	ActionCycleCameraPrevious       ActionID = "cycle_camera_previous"
	ActionLookLeft                  ActionID = "look_left"
	ActionLookRight                 ActionID = "look_right"
	ActionLookBack                  ActionID = "look_back"
	ActionCameraPanHorizontal       ActionID = "camera_pan_horizontal"
	ActionCameraPanVertical         ActionID = "camera_pan_vertical"
	ActionCameraCenter              ActionID = "camera_center"
	ActionMirrorAdjust              ActionID = "mirror_adjust"
	ActionMirrorToggle              ActionID = "mirror_toggle"
	ActionRadioToggle               ActionID = "radio_toggle"
	ActionRadioNextStation          ActionID = "radio_next_station"
	ActionRadioPreviousStation      ActionID = "radio_previous_station"
	ActionRadioVolumeIncrease       ActionID = "radio_volume_increase"
	ActionRadioVolumeDecrease       ActionID = "radio_volume_decrease"
	ActionNavigationToggle          ActionID = "navigation_toggle"
	ActionNavigationZoomIn          ActionID = "navigation_zoom_in"
	ActionNavigationZoomOut         ActionID = "navigation_zoom_out"
	ActionCycleDashboard            ActionID = "cycle_dashboard"
	ActionCycleMultifunctionDisplay ActionID = "cycle_multifunction_display"
	ActionPause                     ActionID = "pause"
)

// Action identifies a command and, for position selectors, its target position.
// Position is one-based for ActionSelectGear and zero-based for
// ActionWiperSetStage and ActionRetarderSetStage. Use zero for low and one for
// high on ActionGearRangeSet and ActionGearSplitterSet. Leave it zero otherwise.
type Action struct {
	ID       ActionID
	Position int
}

// Bindings lists the alternative inputs for each action. Omit actions with no
// imported binding. Game-specific expressions remain in the original Snapshot.
type Bindings map[Action][]Binding

// Binding describes one alternative input. Modifiers must be active together
// with the primary control. An empty Activation means the game's default.
type Binding struct {
	Control    Control
	Modifiers  []Control
	Activation Activation
	Axis       *AxisMapping
}

// Control identifies an input on a device. Code is an identifier supplied by
// the adapter, such as a key code, button number, or axis name. DeviceID can be
// empty when the source format does not identify a device. POVAngle, when set,
// uses hundredths of a degree clockwise from up, as in input.Event.
type Control struct {
	DeviceID string
	Kind     input.Kind
	Code     string
	POVAngle *int32
}

// Activation is the input gesture required to trigger a command.
type Activation string

const (
	ActivationPress      Activation = "press"
	ActivationRelease    Activation = "release"
	ActivationShortPress Activation = "short_press"
	ActivationHold       Activation = "hold"
)

// AxisDirection selects the part of an axis used by a binding. Negative and
// positive refer to the input axis before inversion.
type AxisDirection int8

const (
	AxisFull     AxisDirection = 0
	AxisNegative AxisDirection = -1
	AxisPositive AxisDirection = 1
)

// AxisMapping holds calibration for a bound axis. The optional range and dead
// zone use the source axis units. Use nil when the source omits a value.
type AxisMapping struct {
	Direction AxisDirection
	Inverted  bool
	Range     *AxisRange
	DeadZone  *float64
	Gamma     *float64
}

// AxisRange contains the bounds of an axis in ascending order before inversion.
type AxisRange struct {
	Min float64
	Max float64
}

// BindingDecoder translates an adapter's snapshot into shared actions.
// Implementations must leave the snapshot untouched.
type BindingDecoder interface {
	DecodeBindings(snapshot Snapshot) (Bindings, error)
}
