package main

// Blank imports that only exist for their side effects. They are kept in one
// file so the dependency surface of the binary is obvious.
import (
	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver (pure Go, no CGO)
	_ "time/tzdata"        // embeds the IANA time zone database, so minimal images work
)
