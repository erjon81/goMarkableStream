//go:build arm64

package remarkable

// Model is detected at startup: the Paper Pro and the Paper Pure share the
// arm64 build.
var Model = detectModel("/sys/devices/soc0/machine")

const (
	// ScreenWidth of the remarkable paper pro
	ScreenWidth = 1632
	// ScreenHeight of the remarkable paper pro
	ScreenHeight = 2154

	ScreenSizeBytes = ScreenWidth * ScreenHeight * 4

	PenInputDevice   = "/dev/input/event2"
	TouchInputDevice = "/dev/input/event3"
)

// MaxXValue and MaxYValue are the pen's ABS_X and ABS_Y maximums
// (from /dev/input/event2).
var MaxXValue, MaxYValue = penRange(Model)

// Paper Pure (Tatsu) screen and pen, measured on firmware 3.29.
const (
	paperPureWidth  = 1404
	paperPureHeight = 1872
	paperPureMaxX   = 9620
	paperPureMaxY   = 13000
)

func penRange(m DeviceModel) (int, int) {
	if m == RemarkablePaperPure {
		return paperPureMaxX, paperPureMaxY
	}
	return 11180, 15340
}

func init() {
	if Model == RemarkablePaperPure {
		Config = FramebufferConfig{
			Width:          paperPureWidth,
			Height:         paperPureHeight,
			BytesPerPixel:  BytesPerPixelBGRA,
			SizeBytes:      paperPureWidth * paperPureHeight * BytesPerPixelBGRA,
			UseBGRA:        true,
			TextureFlipped: true,
		}
	}
}
