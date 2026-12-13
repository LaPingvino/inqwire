package inqwire

// AskDraws is how many widths Ask has drawn in this process.
func AskDraws() int64 { return askDraws.Load() }

// DOTLayouts is how many DOT layouts have been made in this process.
func DOTLayouts() int64 { return dotLayouts.Load() }
