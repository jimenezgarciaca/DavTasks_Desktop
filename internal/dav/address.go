package dav

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"strings"
)

const addressBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><c:calendar-user-address-set/></d:prop></d:propfind>`

type addressResponse struct {
	Responses []struct {
		Propstats []struct {
			Hrefs []string `xml:"prop>calendar-user-address-set>href"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// UserAddress devuelve el correo del usuario en el servidor, con el que envía
// las invitaciones, o "" si no tiene ninguno. Requiere un Discover previo.
func (c *Client) UserAddress(ctx context.Context) (string, error) {
	if c.principal == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", c.abs(c.principal), strings.NewReader(addressBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Depth", "0")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		return "", statusError(resp.StatusCode)
	}
	var ms addressResponse
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ms); err != nil {
		return "", err
	}
	for _, r := range ms.Responses {
		for _, ps := range r.Propstats {
			for _, h := range ps.Hrefs {
				h = strings.TrimSpace(h)
				if len(h) > 7 && strings.EqualFold(h[:7], "mailto:") && strings.Contains(h, "@") {
					return h[7:], nil
				}
			}
		}
	}
	return "", nil
}
