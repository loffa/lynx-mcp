package service

import lynx "github.com/IoTOpen/go-lynx"

// emptyMetaIfNil returns missing metadata as an empty object. Lynx search omits metadata on some
// results, such as installations, and tool output schemas reject null where they expect an object.
func emptyMetaIfNil(meta lynx.Meta) lynx.Meta {
	if meta == nil {
		return lynx.Meta{}
	}

	return meta
}
