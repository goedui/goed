package platform

// RegisterFontFiles registers process-private fonts before the first window opens.
var RegisterFontFiles func(paths []string) error
