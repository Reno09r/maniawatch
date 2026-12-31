package lazer

import "golang.org/x/sys/windows/registry"

// registryDirs is the folders an installed stable put in the registry for opening .osz files and osu! links.
func registryDirs() (out []string) {
	for _, id := range []string{"osustable.File.osz", "osu!"} {
		k, err := registry.OpenKey(registry.CLASSES_ROOT, id+`\shell\open\command`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if v, _, err := k.GetStringValue(""); err == nil {
			out = append(out, exeDir(v))
		}
		k.Close()
	}
	return out
}
