package places

// Fresh is an index of the embedded data that has not been loaded yet.
func Fresh() *Index { return New(embedded) }
