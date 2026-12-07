package platform

// RecordLocation identifies one text record in the app's local storage.
type RecordLocation struct {
	Database   string // IndexedDB database
	Key        string // IndexedDB record key
	ConfigPath string // desktop path relative to the user config directory
	PathEnv    string // optional desktop path override
}

// LocalRecord callbacks run on the caller's thread on desktop and asynchronously on Web.
type LocalRecord interface {
	Read(done func(value string, exists bool, err error))
	Write(value string, done func(error))
}
