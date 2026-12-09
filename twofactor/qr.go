package twofactor

import (
	"fmt"
	"strings"

	"github.com/boombuler/barcode/qr"
)

// quietZone is the blank border, in modules, that QR readers need.
const quietZone = 4

// qrSVG renders contents as an SVG QR code, black on white, at least 192
// pixels wide.
func qrSVG(contents string) (string, error) {
	code, err := qr.Encode(contents, qr.M, qr.Auto)
	if err != nil {
		return "", err
	}

	modules := code.Bounds().Dx()
	size := modules + 2*quietZone
	var path strings.Builder
	for y := range modules {
		for x := range modules {
			if r, _, _, _ := code.At(x, y).RGBA(); r == 0 {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+quietZone, y+quietZone)
			}
		}
	}

	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %[1]d %[1]d" width="192" height="192" shape-rendering="crispEdges">`+
			`<rect width="%[1]d" height="%[1]d" fill="#ffffff"/><path fill="#000000" d="%[2]s"/></svg>`,
		size, path.String(),
	), nil
}
