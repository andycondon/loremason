// Package observe is what the core knows of records tracked elsewhere: a
// provider that holds copies of their content, and the fingerprints, text
// and state it reports. The core reads tracked content only through it.
// Until the provider becomes a command, cmd/mason builds the one compiled in.
package observe
