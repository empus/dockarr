package api

import (
	"reflect"
	"regexp"
	"testing"
)

func TestDownloadRefID(t *testing.T) {
	f, _ := reflect.TypeFor[DownloadRef]().FieldByName("ID")
	re := regexp.MustCompile(f.Tag.Get("pattern"))
	for id, want := range map[string]bool{
		"00025a6d-0cd9-4712-8393-690f82c9dd19":                             true, // SABnzbd 5
		"SABnzbd_nzo_p86tgx_1":                                             true, // SABnzbd 4 and before
		"8e1b2f1c6a0d4c4e9f3a1b2c3d4e5f6a7b8c9d0e":                         true, // torrent v1
		"8e1b2f1c6a0d4c4e9f3a1b2c3d4e5f6a7b8c9d0e8e1b2f1c6a0d4c4e9f3a1b2c": true, // v2
		"":                                      false,
		"00025a6d-0cd9-4712-8393-690f82c9dd1":   false,
		"00025a6d-0cd9-4712-8393-690f82c9dd19&": false,
		"../etc":                                false,
	} {
		if re.MatchString(id) != want {
			t.Errorf("%q: match = %v, want %v", id, !want, want)
		}
	}
}
