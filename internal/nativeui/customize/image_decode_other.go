//go:build !darwin

package customize

import "image"

func decodePlatformRaster(_ []byte) image.Image { return nil }
