package locale

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCatalog(t *testing.T) {
	for name, dst := range resources {
		data, err := catalog.ReadFile("zh-TW/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var entries map[string]string
		if err := json.Unmarshal(data, &entries); err != nil {
			t.Fatal(err)
		}
		v := reflect.ValueOf(dst).Elem()
		for i := 0; i < v.NumField(); i++ {
			key := v.Type().Field(i).Name
			if entries[key] == "" || entries[key] != v.Field(i).String() {
				t.Errorf("%s: missing or empty %s", name, key)
			}
			delete(entries, key)
		}
		for key := range entries {
			t.Errorf("%s: unknown key %s", name, key)
		}
	}
}
