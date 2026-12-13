package inqwire

// AskDraws is how many widths Ask has drawn in this process.
func AskDraws() int64 { return askDraws.Load() }
