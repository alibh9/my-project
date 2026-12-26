//go:build !windows

package link

// Find lists nothing outside Windows; name the port with -port instead.
func Find(func(string)) []Candidate { return nil }
