package domain

import "slices"

const (
	MetaDirName      = ".meta"
	ServiceTmpDir    = ".owo.tmp"
	PreviewMaxLength = 50
)

// IsServiceTmpPath reports whether a slash-separated path is the reserved
// service staging directory or lies below it.
func IsServiceTmpPath(rel string) bool {
	return rel == ServiceTmpDir || len(rel) > len(ServiceTmpDir) && rel[:len(ServiceTmpDir)+1] == ServiceTmpDir+"/"
}

const (
	StaticHtmlName  = "index.html"
	StaticMdName    = "index.md"
	StaticCssName   = "index.css"
	StaticJsName    = "index.js"
	StaticCoverName = "cover"

	StaticHeaderMdName   = "header.md"
	StaticHeaderHtmlName = "header.html"
	StaticFooterMdName   = "footer.md"
	StaticFooterHtmlName = "footer.html"
)

const (
	ConfigFileJSON = "config.json"
	ConfigFileYAML = "config.yaml"
	ConfigFileYML  = "config.yml"
)

// ConfigFileNames lists the supported uploads root config files in priority
// order.
var ConfigFileNames = []string{ConfigFileJSON, ConfigFileYAML, ConfigFileYML}

// IsConfigFile reports whether name is one of the reserved root config names.
func IsConfigFile(name string) bool {
	return slices.Contains(ConfigFileNames, name)
}
