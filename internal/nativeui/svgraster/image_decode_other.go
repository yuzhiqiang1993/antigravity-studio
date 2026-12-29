//go:build !darwin

package svgraster

import "image"

func decodePlatformRaster(_ []byte) image.Image { return nil }
