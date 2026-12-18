package imagefx

const (
	Levels            uint32 = 3
	Curves            uint32 = 4
	Solarize          uint32 = 5
	Threshold         uint32 = 6
	Photographic      uint32 = 7
	Bayer4            uint32 = 8
	Halftone          uint32 = 9
	ColorScreen       uint32 = 10
	AdaptiveThreshold uint32 = 11
	Photocopy         uint32 = 12
	Hatch             uint32 = 13
	Stipple           uint32 = 14
	Palette           uint32 = 15
	Smoothing         uint32 = 16
	SpeckleCleanup    uint32 = 17
	Contour           uint32 = 18
	Woodcut           uint32 = 19
	Grain             uint32 = 20
	Distress          uint32 = 21
	ChannelMixer      uint32 = 22
)

func catalogDescriptors() []Descriptor {
	return []Descriptor{{Levels, 1, "levels", Gray8, Gray8, Point, []Parameter{{"black", 0, 254, true}, {"gamma", 0.1, 4, false}, {"white", 1, 255, true}}},
		{Curves, 1, "curves", Gray8, Gray8, Point, []Parameter{{"highlights", 0, 255, true}, {"midtones", 0, 255, true}, {"shadows", 0, 255, true}}},
		{Solarize, 1, "solarize", Gray8, Gray8, Point, []Parameter{{"strength", 0, 1, false}, {"threshold", 0, 256, true}}},
		{Threshold, 1, "threshold", Transmission8, Transmission1, Point, []Parameter{{"cutoff", 0, 255, true}, {"invert", 0, 1, true}}},
		{Photographic, 1, "photographic", Transmission8, Transmission8, Point, []Parameter{}},
		{Bayer4, 1, "bayer-4", Transmission8, Transmission1, Scanline, []Parameter{{"grainMm", 0.05, 2, false}}},
		{Halftone, 1, "halftone", Transmission8, Transmission1, WholeFrame, []Parameter{{"lpi", 5, 75, false}, {"phaseStart", 0, 1, false}, {"phaseWeight", 0, 1, false}}},
		{Halftone, 2, "halftone", Transmission8, Transmission1, WholeFrame, []Parameter{
			{"mode", 0, 2, true}, {"shape", 0, 5, true}, {"angle", 0, 179, true}, {"lpi", 5, 75, false},
			{"markMm", .05, 2, false}, {"minMarkMm", 0, 1, false}, {"minGapMm", 0, 1, false},
			{"midtone", .5, 2.5, false}, {"detail", 0, 1, false}, {"grid", 0, 1, true},
			{"variation", 0, 1, false}, {"seed", 1, 4294967295, true}, {"phaseStart", 0, 1, false}, {"phaseWeight", 0, 1, false}}},
		{ChannelMixer, 1, "channel-mixer", RGBA8, RGBA8, Point, []Parameter{{"red", 0, 100, false}, {"green", 0, 100, false}, {"blue", 0, 100, false}}},
		{ColorScreen, 1, "color-screen", Transmission8, Transmission8, WholeFrame, []Parameter{{"angle", 0, 179, false}, {"lpi", 5, 75, false}, {"pattern", 0, 2, true}}},
		{AdaptiveThreshold, 1, "adaptive-threshold", Transmission8, Transmission1, Neighborhood, []Parameter{{"bias", -64, 64, true}, {"invert", 0, 1, true}, {"radiusMm", 0.1, 5, false}}},
		{Photocopy, 1, "photocopy", Transmission8, Transmission1, Neighborhood, []Parameter{{"cutoff", 1, 254, true}, {"detail", 0, 400, true}, {"invert", 0, 1, true}, {"radiusMm", 0.1, 5, false}}},
		{Hatch, 1, "hatch", Transmission8, Transmission1, Point, []Parameter{{"angle", 0, 179, true}, {"invert", 0, 1, true}, {"layers", 1, 4, true}, {"spacingMm", 0.2, 5, false}, {"strokeMm", 0.05, 1, false}}},
		{Stipple, 1, "stipple", Transmission8, Transmission1, Point, []Parameter{{"density", 0, 100, true}, {"diameterMm", 0.05, 2, false}, {"invert", 0, 1, true}, {"seed", 0, 4294967295, true}, {"spacingMm", 0.1, 5, false}}},
		{Palette, 1, "palette", RGBA8, RGBA8, Point, []Parameter{{"color1", 0, 16777215, true}, {"color2", 0, 16777215, true}, {"color3", 0, 16777215, true}, {"color4", 0, 16777215, true}, {"color5", 0, 16777215, true}, {"color6", 0, 16777215, true}, {"color7", 0, 16777215, true}, {"color8", 0, 16777215, true}, {"colors", 2, 8, true}, {"method", 0, 1, true}}},
		{Smoothing, 1, "smoothing", RGBA8, RGBA8, Neighborhood, []Parameter{{"edgeThreshold", 0, 255, true}, {"radiusPx", 0, 2, true}, {"strength", 0, 1, false}}},
		{SpeckleCleanup, 1, "speckle-cleanup", RGBA8, RGBA8, WholeFrame, []Parameter{{"contrast", 128, 255, true}, {"radiusMm", 0.05, 1, false}, {"strength", 0, 1, false}}},
		{Contour, 1, "contour", RGBA8, RGBA8, WholeFrame, []Parameter{{"invert", 0, 1, true}, {"threshold", 1, 255, true}, {"widthMm", 0.05, 2, false}}},
		{Woodcut, 1, "woodcut", RGBA8, RGBA8, WholeFrame, []Parameter{{"contourStrength", 0, 1, false}, {"invert", 0, 1, true}, {"levels", 2, 16, true}, {"threshold", 1, 255, true}, {"widthMm", 0.05, 2, false}}},
		{Grain, 1, "grain", RGBA8, RGBA8, Point, []Parameter{{"seed", 0, 4294967295, true}, {"sizeMm", 0.05, 5, false}, {"strength", 0, 100, true}}},
		{Distress, 1, "distress", RGBA8, RGBA8, Point, []Parameter{{"density", 0, 100, true}, {"seed", 0, 4294967295, true}, {"sizeMm", 0.05, 5, false}, {"strength", 0, 100, true}, {"tone", 0, 1, true}}}}
}
