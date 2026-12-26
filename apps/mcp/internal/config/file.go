package config

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

//go:embed settings.json
var settings []byte

func jsonSettings(data []byte) (map[string]string, error) {
	var fields, object map[string]any
	if err := json.Unmarshal(settings, &fields); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &object); err != nil {
		if syntax, ok := errors.AsType[*json.SyntaxError](err); ok {
			return nil, fmt.Errorf("invalid JSON at byte %d", syntax.Offset)
		}
		return nil, errors.New("expected a JSON configuration object")
	}
	result := map[string]string{}
	var visit func(map[string]any, map[string]any, string) error
	visit = func(values, schema map[string]any, prefix string) error {
		if values == nil {
			return fmt.Errorf("expected JSON configuration object at %s", prefix)
		}
		for key, v := range values {
			field := prefix + key
			switch f := schema[key].(type) {
			case map[string]any:
				nested, _ := v.(map[string]any)
				if err := visit(nested, f, field+"."); err != nil {
					return err
				}
			case string:
				value, ok := v.(string)
				if f == "PORT" {
					n, ok := v.(float64)
					if !ok || n < 1 || n > 65535 || float64(int(n)) != n {
						return errors.New("port must be an integer between 1 and 65535")
					}
					value = strconv.Itoa(int(n))
				} else if !ok {
					return fmt.Errorf("%s must be a string", field)
				}
				if f == "MCP_TRANSPORT" && value != "http" && value != "stdio" {
					return errors.New("transport must be stdio or http")
				}
				result[f] = value
			default:
				return fmt.Errorf("unknown setting: %s", field)
			}
		}
		return nil
	}
	if err := visit(object, fields, ""); err != nil {
		return nil, err
	}
	return result, nil
}

// Match dotenv's quoted multiline values and comments without shell expansion.
var dotenvLine = regexp.MustCompile(`(?m)^[\t ]*(?:export[\t ]+)?([\w.-]+)(?:[\t ]*=|:[\t ]+)[\t ]*('(?:\\'|[^'])*'|"(?:\\"|[^"])*"|\x60(?:\\\x60|[^\x60])*\x60|[^#\n]*)[\t ]*(?:#.*)?$`)

func dotenvSettings(data []byte) map[string]string {
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	values := map[string]string{}
	for _, match := range dotenvLine.FindAllStringSubmatch(text, -1) {
		v := strings.TrimSpace(match[2])
		if len(v) >= 2 && strings.ContainsRune("'\"`", rune(v[0])) && v[0] == v[len(v)-1] {
			quote := v[0]
			v = v[1 : len(v)-1]
			if quote == '"' {
				v = strings.NewReplacer(`\n`, "\n", `\r`, "\r").Replace(v)
			}
		}
		values[match[1]] = v
	}
	return values
}

func readSettings(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}
	if strings.HasSuffix(path, ".json") {
		values, err := jsonSettings(data)
		if err != nil {
			return nil, fmt.Errorf("configuration %q: %w", path, err)
		}
		return values, nil
	}
	values := dotenvSettings(data)
	if len(values) == 0 {
		return nil, fmt.Errorf("expected dotenv settings in %s", path)
	}
	return values, nil
}

func LoadStartup(path *string) error {
	values := map[string]string{}
	if path != nil {
		var err error
		values, err = readSettings(*path)
		if err != nil {
			return err
		}
	}

	for _, pair := range os.Environ() {
		key, value, _ := strings.Cut(pair, "=")
		values[key] = value
	}
	Set(FromEnv(values))
	return nil
}

func Parse(data []byte) (AppConfig, error) {
	settings, err := jsonSettings(data)
	if err != nil {
		return AppConfig{}, err
	}
	return FromEnv(settings), nil
}
