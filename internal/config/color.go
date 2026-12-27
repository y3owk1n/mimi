package config

import (
	"strconv"
	"strings"

	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// Color is a color as the config spells it, each channel from 0 to 1. With
// Accent set it is the accent color from System Settings at Alpha, and the
// other channels are 0.
type Color struct {
	Red, Green, Blue, Alpha float64

	Accent bool
}

// accentWord stands for the accent color where a color has its rrggbb.
const accentWord = "accent"

// channelMax is the largest value a two-digit hex channel holds.
const (
	channelMax = 255
	// rgbChannels and argbChannels are how many channels a color is
	// written with, without and with its alpha.
	rgbChannels  = 3
	argbChannels = 4
)

// ParseColor reads a color written as #rrggbb or #aarrggbb, the leading #
// optional. The alpha comes first when given, as the Android and Compose
// conventions write it, and is 1 when left out. The word accent in place of
// rrggbb is the accent color.
func ParseColor(text string) (Color, error) {
	hex := strings.TrimPrefix(strings.TrimSpace(text), "#")

	hex, accent := strings.CutSuffix(hex, accentWord)
	if accent {
		hex += "000000"
	}

	if len(hex) != 6 && len(hex) != 8 {
		return Color{}, derrors.Newf(
			derrors.CodeInvalidConfig,
			"color %q must be #rrggbb, #aarrggbb or accent",
			text,
		)
	}

	// Channels in the order written, alpha first when there are four.
	values := make([]float64, 0, argbChannels)

	for index := range len(hex) / 2 {
		value, err := strconv.ParseUint(hex[index*2:index*2+2], 16, 8)
		if err != nil {
			return Color{}, derrors.Newf(
				derrors.CodeInvalidConfig,
				"color %q must be #rrggbb, #aarrggbb or accent",
				text,
			)
		}

		values = append(values, float64(value)/channelMax)
	}

	if len(values) == rgbChannels {
		values = append([]float64{1}, values...)
	}

	return Color{
		Alpha: values[0], Red: values[1], Green: values[2], Blue: values[3], Accent: accent,
	}, nil
}

// WithAccent is c with appearance.accent in place of the word accent in every
// color. Without one, the word stays and is the accent color in System
// Settings.
func (c Config) WithAccent() Config {
	accent := strings.TrimPrefix(strings.TrimSpace(c.Appearance.Accent), "#")
	if accent == "" {
		return c
	}

	for _, color := range []*string{
		&c.Border.ActiveColor,
		&c.Border.InactiveColor,
		&c.Tiling.Dropzone.Color,
		&c.Tiling.Dropzone.OutlineColor,
		&c.Tiling.Dropzone.TargetColor,
		&c.Tiling.Dropzone.TargetOutlineColor,
	} {
		alpha, found := strings.CutSuffix(strings.TrimSpace(*color), accentWord)
		if found {
			*color = alpha + accent
		}
	}

	return c
}

// validAccent reports whether text can be appearance.accent: a color with no
// alpha, since each color that says accent brings its own.
func validAccent(text string) bool {
	color, err := ParseColor(text)

	return err == nil && !color.Accent &&
		len(strings.TrimPrefix(strings.TrimSpace(text), "#")) == rgbChannels*2
}
