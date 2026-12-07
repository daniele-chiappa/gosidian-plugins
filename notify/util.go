package main

import (
	"regexp"
	"strconv"
)

func itoa(n int) string { return strconv.Itoa(n) }

func regexpMust(s string) *regexp.Regexp { return regexp.MustCompile(s) }
