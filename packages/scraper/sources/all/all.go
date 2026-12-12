// Package all registers every source. Import it for its side effects:
//
//	import _ "pagehouse/scraper/sources/all"
//
// When you add a new language package under sources/, add it here.
package all

import (
	_ "pagehouse/scraper/sources/en"
)
