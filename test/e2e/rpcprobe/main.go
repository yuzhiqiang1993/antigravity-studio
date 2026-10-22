package main

import (
	"fmt"
	"reflect"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/service"
)

func main() {
	t := reflect.TypeOf(&service.StudioService{})
	fmt.Println(t.Elem().Name())
	for _, name := range []string{"CheckForUpdate", "InstallUpdate"} {
		_, ok := t.MethodByName(name)
		fmt.Printf("%s %v\n", name, ok)
	}
}
