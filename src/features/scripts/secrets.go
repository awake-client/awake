package scripts

import (
	"github.com/dop251/goja"

	"github.com/awake-client/awake/src/domain"
	"github.com/awake-client/awake/src/shared/jsruntime"
)

// lazySecrets knows the getters that stand for the secrets a script has not
// read yet.
type lazySecrets struct {
	runtime *goja.Runtime
	getters map[string]goja.Value
	// describe is Object.getOwnPropertyDescriptor, taken before the script
	// runs so it cannot be replaced.
	describe goja.Callable
}

// defineSecrets adds the secrets to the variables object as getters, which
// become plain values once read. Assigning or deleting one works as for any
// other variable, and does not read it.
func defineSecrets(runtime *goja.Runtime, variablesObject *goja.Object, secrets *domain.ScriptSecrets, deadline *jsruntime.Deadline) lazySecrets {
	lazy := lazySecrets{runtime: runtime, getters: map[string]goja.Value{}}
	if secrets == nil {
		return lazy
	}
	lazy.describe, _ = goja.AssertFunction(runtime.GlobalObject().Get("Object").ToObject(runtime).Get("getOwnPropertyDescriptor"))

	define := func(name string, value goja.Value) {
		_ = variablesObject.DefineDataProperty(name, value, goja.FLAG_TRUE, goja.FLAG_TRUE, goja.FLAG_TRUE)
	}
	for _, name := range secrets.Names {
		getter := runtime.ToValue(func(goja.FunctionCall) goja.Value {
			value := runtime.ToValue(readSecret(runtime, secrets, name, deadline))
			define(name, value)
			return value
		})
		setter := runtime.ToValue(func(call goja.FunctionCall) goja.Value {
			define(name, call.Argument(0))
			return goja.Undefined()
		})
		lazy.getters[name] = getter
		_ = variablesObject.DefineAccessorProperty(name, getter, setter, goja.FLAG_TRUE, goja.FLAG_TRUE)
	}
	return lazy
}

// isUnread reports whether the variable is still the getter of a secret.
func (lazy lazySecrets) isUnread(variablesObject *goja.Object, name string) bool {
	getter, found := lazy.getters[name]
	if !found {
		return false
	}
	descriptor, err := lazy.describe(goja.Undefined(), variablesObject, lazy.runtime.ToValue(name))
	if err != nil {
		// Reading it to find out could open the vault.
		return true
	}
	object, isObject := descriptor.(*goja.Object)
	return isObject && getter.StrictEquals(object.Get("get"))
}

// readSecret throws in the script when the secret cannot be read. The user may
// have to unlock a vault, which does not count as time spent by the script.
func readSecret(runtime *goja.Runtime, secrets *domain.ScriptSecrets, name string, deadline *jsruntime.Deadline) string {
	deadline.Pause()
	value, err := secrets.Read(name)
	deadline.Resume()
	if err != nil {
		panic(runtime.NewGoError(err))
	}
	return value
}
