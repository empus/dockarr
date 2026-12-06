package catalog

import (
	"io/fs"
	"testing/fstest"
)

func fsWith(manifest string) fs.FS {
	return fstest.MapFS{
		"global.yaml":      {Data: []byte("[]")},
		"manifests/x.yaml": {Data: []byte(manifest)},
	}
}
