package mfa

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// QRCodeSVG renders a provisioning URI as a QR code in SVG.
//
// It is drawn on the server so every client gets the same scannable image
// with no QR library of its own, and so the secret never goes to a
// third-party QR service (pasting an otpauth URI into an online generator
// hands someone the second factor). Medium error correction, a four-module
// quiet zone, black on white: what authenticator apps scan most reliably,
// whatever the page's theme.
func QRCodeSVG(uri string) (string, error) {
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return "", err
	}
	const quiet = 4
	n := code.Size + 2*quiet
	var path strings.Builder
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="QR code for your authenticator app"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`,
		n, n, n, n, path.String()), nil
}
