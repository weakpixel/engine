package worldedit

// SetWorldScript sets the world's "script", the import path of the script
// library that builds what is in the world ("caves/lib/setup"); "" removes
// it. A path that cannot be a library's folder is an error and the text is
// unchanged. Whether the library exists is not checked.
func SetWorldScript(doc []byte, script string) ([]byte, error) {
	if _, err := open(doc); err != nil {
		return nil, err
	}
	if script == "" {
		return done(remove(doc, "script"))
	}
	return done(set(doc, script, "script"))
}
