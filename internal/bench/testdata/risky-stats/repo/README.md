# cache

Every HTTP request goroutine calls Cache.Get, so it is hit from many goroutines
at once. Reads of cached keys must not queue behind each other.
