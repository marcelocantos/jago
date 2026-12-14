// Historical review inputs include files meant to be copied into
// different packages and stand-alone programs sharing a directory.
// Keep those inputs byte-for-byte outside the product module's ./...
module github.com/marcelocantos/jago/docs/reviews

go 1.27.4

require github.com/marcelocantos/jago v0.0.0

replace github.com/marcelocantos/jago => ../..
