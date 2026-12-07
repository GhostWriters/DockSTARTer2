package appenv

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrImageNotForArch is VariantSuffix's error for an arch file the chosen image
// doesn't have: that image isn't available on the arch.
var ErrImageNotForArch = errors.New("image not available for this architecture")

// ImageSourceVar is the name of appName's image source variable.
func ImageSourceVar(appName string) string {
	return strings.ToUpper(appName) + "__IMAGE_SOURCE"
}

// NormalizeImageSource returns value as an image source: trimmed and lowercased,
// with "default" meaning the same as blank, the template's default image.
func NormalizeImageSource(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "default" {
		return ""
	}
	return value
}

// ImageSource returns appName's image source from envFile, normalized; blank is
// the template's default image.
func ImageSource(appName, envFile string) string {
	value, _ := Get(ImageSourceVar(appName), envFile)
	return NormalizeImageSource(value)
}

// variantPattern returns fileSuffix with "-source" before its .yml, so
// "*.x86_64.yml" becomes "*.x86_64-hotio.yml".
func variantPattern(fileSuffix, source string) string {
	return strings.TrimSuffix(fileSuffix, ".yml") + "-" + source + ".yml"
}

// validImageSource matches an image source name: lowercase letters and digits,
// as the templates name their variants.
var validImageSource = regexp.MustCompile(`^[a-z0-9]+$`)

// HasImageSource reports whether appName's template has any file for image
// source source: a file named <name>-<source>.yml. A name with anything but
// lowercase letters and digits never has one.
func HasImageSource(appName, source string) bool {
	if !validImageSource.MatchString(source) {
		return false
	}
	matches, _ := filepath.Glob(filepath.Join(TemplateFolder(appName), "*-"+source+".yml"))
	return len(matches) > 0
}

// VariantSuffix returns the file suffix to use for fileSuffix with image source
// source, and skip when that image doesn't use the file at all. Blank source uses
// fileSuffix. A variant's copy replaces the untagged file; an empty copy means
// the image doesn't use it. Other files fall back to the untagged file, except an
// arch file (isArch): an image without one isn't available on that arch.
func VariantSuffix(appName, fileSuffix, source string, isArch bool) (suffix string, skip bool, err error) {
	if source == "" {
		return fileSuffix, false, nil
	}
	pattern := variantPattern(fileSuffix, source)
	info, err := os.Stat(TemplateFile(appName, pattern))
	switch {
	case err == nil && info.Size() == 0 && isArch:
		return "", false, ErrImageNotForArch
	case err == nil && info.Size() == 0:
		return "", true, nil
	case err == nil:
		return pattern, false, nil
	case !os.IsNotExist(err):
		return "", false, err
	case isArch:
		return "", false, ErrImageNotForArch
	default:
		return fileSuffix, false, nil
	}
}
