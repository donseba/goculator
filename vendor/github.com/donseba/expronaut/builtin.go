package expronaut

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"
)

type bifFunc func(context.Context, ...any) (any, error)
type bif map[string]bifFunc

var BuiltinFunctions = bif{}

func RegisterFunction(name string, function bifFunc) {
	BuiltinFunctions[name] = function
}

func init() {
	BuiltinFunctions = bif{}

	b := BuiltinFunctions

	// mathematical functions
	b["add"] = b.Add       // add two numbers
	b["sub"] = b.Sub       // subtract two numbers
	b["mul"] = b.Mul       // multiply two numbers
	b["div"] = b.Div       // divide two numbers
	b["divint"] = b.DivInt // divide two numbers and return the integer remainder 5//4=1
	b["mod"] = b.Mod       // modulo of two numbers
	b["exp"] = b.Exp       // raise a number to the power of another number
	b["sqrt"] = b.Sqrt     // square root of a number
	b["pow"] = b.Pow       // raise a number to the power of another number
	b["log"] = b.Log       // logarithm of a number
	b["log10"] = b.Log10   // base 10 logarithm of a number
	b["log2"] = b.Log2     // base 2 logarithm of a number
	b["sin"] = b.Sin       // sine of an angle in radians
	b["cos"] = b.Cos       // cosine of an angle in radians
	b["tan"] = b.Tan       // tangent of an angle in radians
	b["asin"] = b.Asin     // arc sine of a value
	b["acos"] = b.Acos     // arc cosine of a value
	b["atan"] = b.Atan     // arc tangent of a value
	b["sinh"] = b.Sinh     // hyperbolic sine of a number
	b["cosh"] = b.Cosh     // hyperbolic cosine of a number
	b["tanh"] = b.Tanh     // hyperbolic tangent of a number
	b["ceil"] = b.Ceil     // round a number up to the nearest integer
	b["floor"] = b.Floor   // round a number down to the nearest integer
	b["round"] = b.Round   // round a number to the nearest integer
	b["abs"] = b.Abs       // absolute value of a number
	b["double"] = b.Double // double a number
	b["root"] = b.Root     // nth root of a number

	b["hypot"] = b.Hypot     // hypotenuse of a right-angled triangle
	b["deg2rad"] = b.Deg2Rad // convert degrees to radians
	b["rad2deg"] = b.Rad2Deg // convert radians to degrees

	// statistical functions
	b["mean"] = b.Mean     // mean of two or more numbers
	b["median"] = b.Median // median of two or more numbers
	b["stddev"] = b.StdDev // standard deviation of two or more numbers
	b["max"] = b.Max       // maximum of two or more numbers
	b["min"] = b.Min       // minimum of two or more numbers

	// array functions
	b["filter"] = b.Filter   // filter an array based on a condition
	b["map"] = b.Map         // apply a function to each element of an array
	b["reduce"] = b.Reduce   // reduce an array to a single value
	b["sum"] = b.Sum         // sum of two or more numbers
	b["shuffle"] = b.Shuffle // shuffle an array
	b["concat"] = b.Concat   // concatenate two or more arrays
	b["reverse"] = b.Reverse // reverse an array
	b["sort"] = b.Sort       // sort an array
	b["unique"] = b.Unique   // remove duplicate elements from an array
	b["slice"] = b.Slice     // slice an array

	// random functions
	b["rand"] = b.Rand // generate a random number

	// date and time functions
	b["date"] = b.Date         // parse a string into a date
	b["time"] = b.Time         // parse a string into a time
	b["datetime"] = b.DateTime // parse a string into a date and time
	b["diffdate"] = b.DiffDate // difference between two dates
	b["difftime"] = b.DiffTime // difference between two times

	// utility functions
	b["len"] = b.Len // length of a string or array

	// hashing functions
	b["sha256"] = b.Sha256 // SHA-256 hash
	b["sha512"] = b.Sha512 // SHA-512 hash

	// statistical functions
	b["mode"] = b.Mode         // mode of two or more numbers
	b["variance"] = b.Variance // variance of two or more numbers

	// monetary functions
	b["pv"] = b.Pv // present value of an investment at a specified rate of return
	b["fv"] = b.Fv // future value of an investment at a specified rate of return
}

// maxEvaluationDepth limits how deep filter and map can be nested. Their
// expression can be a variable, which makes endless recursion possible.
const maxEvaluationDepth = 50

type evaluationDepthKey struct{}

// nestedContext returns the context for evaluating an expression inside a function.
func nestedContext(ctx context.Context) (context.Context, error) {
	depth, _ := ctx.Value(evaluationDepthKey{}).(int)
	if depth >= maxEvaluationDepth {
		return nil, newError(CodeTooDeep, "expressions are nested too deeply")
	}
	return context.WithValue(ctx, evaluationDepthKey{}, depth+1), nil
}

// unsupportedArguments returns the error for arguments of a type the function can not handle.
func unsupportedArguments(name string, args []any) error {
	types := make([]string, len(args))
	for i, arg := range args {
		types[i] = fmt.Sprintf("%T", arg)
	}
	return newError(CodeArgumentType, "%s function does not support arguments of type (%s)", name, strings.Join(types, ", "))
}

// listArguments returns the arguments of a function that takes a list of values,
// with the values of arrays in place of the arrays.
func listArguments(name string, minimum int, args []any) ([]any, error) {
	if len(args) == 0 {
		return nil, newError(CodeArgumentCount, "%s function expects at least one argument", name)
	}

	values := flatten(args)
	if len(values) < minimum {
		return nil, newError(CodeNotEnoughValues, "%s function expects at least %d value(s), got %d", name, minimum, len(values))
	}

	return values, nil
}

func flatten(args []any) []any {
	values := make([]any, 0, len(args))
	for _, arg := range args {
		if array, ok := arg.([]any); ok {
			values = append(values, flatten(array)...)
			continue
		}
		values = append(values, arg)
	}
	return values
}

// toArray returns the values as an array that all functions accept.
func toArray[T any](values []T) []any {
	array := make([]any, len(values))
	for i, value := range values {
		array[i] = value
	}
	return array
}

var errDivisionByZero = newError(CodeDivisionByZero, "division by zero")

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// truncateInt converts a number to an int, discarding its fraction.
func truncateInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		return int(n), true
	}
	return 0, false
}

// Abs Calculates the absolute value of a number.
func (bif bif) Abs(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "abs function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		if arg < 0 {
			return -arg, nil
		}
		return arg, nil
	case float64:
		return math.Abs(arg), nil
	default:
		return nil, newError(CodeArgumentType, "abs function expects a number argument")
	}
}

// Acos Computes the arc cosine of a value; returns the angle in radians.
func (bif bif) Acos(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "acos function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Acos(float64(arg)), nil
	case float64:
		return math.Acos(arg), nil
	default:
		return nil, newError(CodeArgumentType, "acos function expects a number argument")
	}
}

// Add Adds two numbers together.
func (bif bif) Add(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "add function expects exactly two arguments got %d", len(args))
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return a + b, nil
		case float64:
			return float64(a) + b, nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return a + float64(b), nil
		case float64:
			return a + b, nil
		}
	case string:
		switch b := args[1].(type) {
		case string:
			return a + b, nil
		}
	}
	return nil, unsupportedArguments("add", args)
}

// Asin Computes the arc sine of a value; returns the angle in radians.
func (bif bif) Asin(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "asin function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Asin(float64(arg)), nil
	case float64:
		return math.Asin(arg), nil
	default:
		return nil, newError(CodeArgumentType, "asin function expects a number argument")
	}
}

// Atan Computes the arc tangent of a value; returns the angle in radians.
func (bif bif) Atan(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "atan function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Atan(float64(arg)), nil
	case float64:
		return math.Atan(arg), nil
	default:
		return nil, newError(CodeArgumentType, "atan function expects a number argument")
	}
}

// Ceil Rounds a number up to the nearest integer.
func (bif bif) Ceil(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "ceil function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return arg, nil
	case float64:
		return int(math.Ceil(arg)), nil
	default:
		return nil, newError(CodeArgumentType, "ceil function expects a number argument")
	}
}

// Cos Calculates the cosine of an angle in radians.
func (bif bif) Cos(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "cos function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Cos(float64(arg)), nil
	case float64:
		return math.Cos(arg), nil
	default:
		return nil, newError(CodeArgumentType, "cos function expects a number argument")
	}
}

// Cosh Calculates the hyperbolic cosine of a number.
func (bif bif) Cosh(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "cosh function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Cosh(float64(arg)), nil
	case float64:
		return math.Cosh(arg), nil
	default:
		return nil, newError(CodeArgumentType, "cosh function expects a number argument")
	}
}

// Concat Combines two or more arrays into one.
func (bif bif) Concat(ctx context.Context, args ...any) (any, error) {
	if len(args) < 2 {
		return nil, newError(CodeArgumentCount, "concat function expects at least two arguments")
	}

	var result string
	for _, arg := range args {
		switch a := arg.(type) {
		case string:
			result += a
		default:
			return nil, newError(CodeArgumentType, "concat function expects string arguments")
		}
	}

	return result, nil
}

// Date Parses a string into a date.
func (bif bif) Date(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "date function expects a single argument")
	}

	sd, ok := args[0].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "date function expects a string argument")
	}

	t, err := time.Parse(time.DateOnly, sd)
	if err != nil {
		return nil, newError(CodeArgumentValue, "%w", err)
	}

	return t, nil
}

// DateTime Parses a string into a date and time.
func (bif bif) DateTime(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "datetime function expects a single argument")
	}

	sd, ok := args[0].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "datetime function expects a string argument")
	}

	t, err := time.Parse(time.DateTime, sd)
	if err != nil {
		return nil, newError(CodeArgumentValue, "%w", err)
	}

	return t, nil
}

// Deg2Rad Converts degrees to radians.
func (bif bif) Deg2Rad(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "deg2rad function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return float64(arg) * math.Pi / 180, nil
	case float64:
		return arg * math.Pi / 180, nil
	default:
		return nil, newError(CodeArgumentType, "deg2rad function expects a number argument")
	}
}

// Div Divides two numbers. The result is an int when two ints divide evenly, and a float otherwise.
func (bif bif) Div(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "div function expects exactly two arguments")
	}

	a, okA := args[0].(int)
	b, okB := args[1].(int)
	if okA && okB && b != 0 && a%b == 0 {
		return a / b, nil
	}

	dividend, okA := toFloat(args[0])
	divisor, okB := toFloat(args[1])
	if !okA || !okB {
		return nil, unsupportedArguments("div", args)
	}

	if divisor == 0 {
		return nil, errDivisionByZero
	}

	return dividend / divisor, nil
}

// DiffDate Calculates the difference between two dates.
func (bif bif) DiffDate(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "diffdate function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case time.Time:
		switch b := args[1].(type) {
		case time.Time:
			if a.After(b) {
				return a.Sub(b), nil
			}

			return b.Sub(a), nil
		}
	}

	return nil, unsupportedArguments("diffdate", args)
}

// DivInt Divides two numbers and returns an integer.
func (bif bif) DivInt(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "div function expects exactly two arguments")
	}

	a, okA := truncateInt(args[0])
	b, okB := truncateInt(args[1])
	if !okA || !okB {
		return nil, unsupportedArguments("divint", args)
	}

	if b == 0 {
		return nil, errDivisionByZero
	}

	return a / b, nil
}

// DiffTime Calculates the difference between two times.
func (bif bif) DiffTime(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "difftime function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case time.Time:
		switch b := args[1].(type) {
		case time.Time:
			if a.After(b) {
				return a.Sub(b), nil
			}
			return b.Sub(a), nil
		}
	}

	return nil, unsupportedArguments("difftime", args)
}

// Double Doubles a number.
func (bif bif) Double(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "double function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		return a * 2, nil
	case float64:
		return a * 2, nil
	}

	return nil, unsupportedArguments("double", args)
}

// Env Retrieves an environment variable. It is not registered by default, because
// environment variables often hold secrets. Only register it when every
// expression can be trusted: RegisterFunction("env", BuiltinFunctions.Env)
func (bif bif) Env(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "env function expects a single argument")
	}

	key, ok := args[0].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "env function expects a string argument")
	}

	return os.Getenv(key), nil
}

// Exp Raises a number to the power of another number.
func (bif bif) Exp(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "exp function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return math.Pow(float64(a), float64(b)), nil
		case float64:
			return math.Pow(float64(a), b), nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return math.Pow(a, float64(b)), nil
		case float64:
			return math.Pow(a, b), nil
		}
	}

	return nil, unsupportedArguments("exp", args)
}

// Filter Filters an array based on a condition.
func (bif bif) Filter(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "filter function expects exactly two arguments: an array and an expression")
	}

	array, ok := args[0].([]any)
	if !ok {
		return nil, newError(CodeArgumentType, "first argument to filter must be an array")
	}

	expr, ok := args[1].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "second argument to filter must be a string expression")
	}

	ctx, err := nestedContext(ctx)
	if err != nil {
		return nil, err
	}

	var filteredArray []any
	for _, element := range array {
		// Prepare the context for the expression evaluation
		itemCtx := SetVariables(ctx, map[string]any{"x": element})

		// Evaluate the expression in the context of the current element
		result, err := Evaluate(itemCtx, expr)
		if err != nil {
			return nil, nestedError(expr, err)
		}

		// Check if the result is true and include the element in the filtered array
		if include, ok := result.(bool); ok && include {
			filteredArray = append(filteredArray, element)
		}
	}

	return filteredArray, nil
}

// Floor Rounds a number down to the nearest integer.
func (bif bif) Floor(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "floor function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return arg, nil
	case float64:
		return int(math.Floor(arg)), nil
	default:
		return nil, newError(CodeArgumentType, "floor function expects a number argument")
	}
}

// Fv Calculates the future value of an investment at a specified rate of return.
func (bif bif) Fv(ctx context.Context, args ...any) (any, error) {
	if len(args) != 3 {
		return nil, newError(CodeArgumentCount, "fv function expects exactly three arguments: present value, interest rate, and number of periods")
	}

	var (
		pv   float64
		rate float64
		n    float64
	)

	switch a := args[0].(type) {
	case int:
		pv = float64(a)
	case float64:
		pv = a
	default:
		return nil, newError(CodeArgumentType, "first argument (present value) must be a number")
	}

	switch a := args[1].(type) {
	case int:
		rate = float64(a)
	case float64:
		rate = a
	default:
		return nil, newError(CodeArgumentType, "second argument (interest rate) must be a number")
	}

	switch a := args[2].(type) {
	case int:
		n = float64(a)
	case float64:
		n = a
	default:
		return nil, newError(CodeArgumentType, "third argument (number of periods) must be a number")
	}

	// Calculate the future value
	fvr := math.Pow(1+rate, n)
	fv := pv * fvr

	return fv, nil
}

// Hypot Calculates the hypotenuse of a right-angled triangle.
func (bif bif) Hypot(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "hypot function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return math.Hypot(float64(a), float64(b)), nil
		case float64:
			return math.Hypot(float64(a), b), nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return math.Hypot(a, float64(b)), nil
		case float64:
			return math.Hypot(a, b), nil
		}
	}

	return nil, unsupportedArguments("hypot", args)
}

// Len Returns the length of a string or array.
func (bif bif) Len(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "len function expects a single argument")
	}

	switch arg := args[0].(type) {
	case string:
		return len(arg), nil
	case []any:
		return len(arg), nil
	default:
		return nil, newError(CodeArgumentType, "len function expects a string or array argument")
	}
}

// Log Calculates the logarithm of a number.
func (bif bif) Log(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "log function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return math.Log(float64(a)) / math.Log(float64(b)), nil
		case float64:
			return math.Log(float64(a)) / math.Log(b), nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return math.Log(a) / math.Log(float64(b)), nil
		case float64:
			return math.Log(a) / math.Log(b), nil
		}
	}

	return nil, unsupportedArguments("log", args)
}

// Log10 Calculates the base 10 logarithm of a number.
func (bif bif) Log10(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "log10 function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Log10(float64(arg)), nil
	case float64:
		return math.Log10(arg), nil
	default:
		return nil, newError(CodeArgumentType, "log10 function expects a number argument")
	}
}

// Log2 Calculates the base 2 logarithm of a number.
func (bif bif) Log2(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "log2 function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Log2(float64(arg)), nil
	case float64:
		return math.Log2(arg), nil
	default:
		return nil, newError(CodeArgumentType, "log2 function expects a number argument")
	}
}

// Map Applies a function to each element of an array.
func (bif bif) Map(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "map function expects exactly two arguments: an array and an expression")
	}

	array, ok := args[0].([]any)
	if !ok {
		return nil, newError(CodeArgumentType, "first argument to map must be an array")
	}

	expr, ok := args[1].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "second argument to map must be a string expression")
	}

	ctx, err := nestedContext(ctx)
	if err != nil {
		return nil, err
	}

	var mappedArray []any
	for i, element := range array {
		// Prepare the context for the expression evaluation
		itemCtx := SetVariables(ctx, map[string]any{"_i": i, "_x": element})

		//// would it be logical to also pass the next element in the array?
		//ctx = SetVariables(ctx, map[string]any{"_y": element})

		// Evaluate the expression in the context of the current element
		transformedElement, err := Evaluate(itemCtx, expr)
		if err != nil {
			return nil, nestedError(expr, err)
		}

		// Add the result of the transformation to the mapped array
		mappedArray = append(mappedArray, transformedElement)
	}

	return mappedArray, nil
}

// Max Returns the maximum of two or more numbers.
func (bif bif) Max(ctx context.Context, args ...any) (any, error) {
	args, err := listArguments("max", 1, args)
	if err != nil {
		return nil, err
	}

	var m float64
	for i, arg := range args {
		switch a := arg.(type) {
		case int:
			if i == 0 {
				m = float64(a)
				continue
			}

			if float64(a) > m {
				m = float64(a)
			}
		case float64:
			if i == 0 || a > m {
				m = a
			}
		default:
			return nil, newError(CodeArgumentType, "max function expects number arguments")
		}
	}

	return m, nil
}

// Mean Calculates the mean of two or more numbers.
func (bif bif) Mean(ctx context.Context, args ...any) (any, error) {
	args, err := listArguments("mean", 1, args)
	if err != nil {
		return nil, err
	}

	var sum float64
	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			sum += float64(a)
		case float64:
			sum += a
		default:
			return nil, newError(CodeArgumentType, "mean function expects number arguments")
		}
	}

	return sum / float64(len(args)), nil
}

// Median Calculates the median of two or more numbers.
func (bif bif) Median(ctx context.Context, args ...any) (any, error) {
	var median = func(a []float64) (float64, error) {
		if len(a) == 0 {
			return 0, nil
		}

		if len(a) == 1 {
			return a[0], nil
		}

		if len(a)%2 == 0 {
			return (a[len(a)/2-1] + a[len(a)/2]) / 2, nil
		}

		return a[len(a)/2], nil
	}

	args, err := listArguments("median", 1, args)
	if err != nil {
		return nil, err
	}

	var a []float64
	for _, arg := range args {
		switch arg := arg.(type) {
		case int:
			a = append(a, float64(arg))
		case float64:
			a = append(a, arg)
		default:
			return nil, newError(CodeArgumentType, "median function expects number arguments")
		}
	}

	sort.Float64s(a)

	return median(a)
}

// Min Returns the minimum of two or more numbers.
func (bif bif) Min(ctx context.Context, args ...any) (any, error) {
	args, err := listArguments("min", 1, args)
	if err != nil {
		return nil, err
	}

	// Initialize m with the first argument's value.
	var m float64
	var initialized bool
	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			if !initialized {
				m = float64(a)
				initialized = true
				continue
			}
			if float64(a) < m {
				m = float64(a)
			}
		case float64:
			if !initialized {
				m = a
				initialized = true
				continue
			}
			if a < m {
				m = a
			}
		default:
			return nil, newError(CodeArgumentType, "min function expects number arguments, got %T", arg)
		}
	}

	// Ensure the return type matches the input.
	// If all inputs were int, return an int.
	allInt := true
	for _, arg := range args {
		if _, ok := arg.(float64); ok {
			allInt = false
			break
		}
	}
	if allInt {
		return int(m), nil
	}

	return m, nil
}

// Mod Returns the remainder of a division.
func (bif bif) Mod(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "mod function expects exactly two arguments")
	}

	a, okA := truncateInt(args[0])
	b, okB := truncateInt(args[1])
	if !okA || !okB {
		return nil, unsupportedArguments("mod", args)
	}

	if b == 0 {
		return nil, errDivisionByZero
	}

	return a % b, nil
}

// Mode Returns the mode of two or more numbers.
func (bif bif) Mode(ctx context.Context, args ...any) (any, error) {
	args, err := listArguments("mode", 1, args)
	if err != nil {
		return nil, err
	}

	var mode = func(a []float64) (float64, error) {
		if len(a) == 0 {
			return 0, nil
		}

		m := make(map[float64]int)
		for _, v := range a {
			m[v]++
		}

		// Go through the numbers in order, the first one wins a tie.
		maxim := a[0]
		for _, v := range a {
			if m[v] > m[maxim] {
				maxim = v
			}
		}

		return maxim, nil
	}

	var a []float64
	for _, arg := range args {
		switch arg := arg.(type) {
		case int:
			a = append(a, float64(arg))
		case float64:
			a = append(a, arg)
		default:
			return nil, newError(CodeArgumentType, "mode function expects number arguments")
		}
	}

	return mode(a)
}

// Mul Multiplies two numbers together.
func (bif bif) Mul(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "mul function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return a * b, nil
		case float64:
			return float64(a) * b, nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return a * float64(b), nil
		case float64:
			return a * b, nil
		}
	}

	return nil, unsupportedArguments("mul", args)
}

// Pow Raises a number to the power of another number.
func (bif bif) Pow(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "pow function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return math.Pow(float64(a), float64(b)), nil
		case float64:
			return math.Pow(float64(a), b), nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return math.Pow(a, float64(b)), nil
		case float64:
			return math.Pow(a, b), nil
		}
	}

	return nil, unsupportedArguments("pow", args)
}

// Pv Calculates the present value of an investment at a specified rate of return.
func (bif bif) Pv(ctx context.Context, args ...any) (any, error) {
	if len(args) != 3 {
		return nil, newError(CodeArgumentCount, "pv function expects exactly three arguments")
	}

	// fv float64, r float64, n float64
	var (
		fv float64
		n  float64
		r  float64
	)

	switch a := args[0].(type) {
	case int:
		fv = float64(a)
	case float64:
		fv = a
	default:
		return nil, newError(CodeArgumentType, "pv function expects a number argument")
	}

	switch a := args[1].(type) {
	case int:
		r = float64(a)
	case float64:
		r = a
	default:
		return nil, newError(CodeArgumentType, "pv function expects a number argument")
	}

	switch a := args[2].(type) {
	case int:
		n = float64(a)
	case float64:
		n = a
	default:
		return nil, newError(CodeArgumentType, "pv function expects a number argument")
	}

	// Calculate (1 + r)^n using the Pow method
	denominator, err := bif.Pow(ctx, 1+r, n)
	if err != nil {
		return 0, err
	}

	// Divide FV by (1 + r)^n
	pv, err := bif.Div(ctx, fv, denominator)
	if err != nil {
		return 0, err
	}

	return pv, nil
}

// Rad2Deg Converts radians to degrees.
func (bif bif) Rad2Deg(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "rad2deg function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return float64(arg) * 180 / math.Pi, nil
	case float64:
		return arg * 180 / math.Pi, nil
	default:
		return nil, newError(CodeArgumentType, "rad2deg function expects a number argument")
	}
}

// Rand Generates a random number.
func (bif bif) Rand(ctx context.Context, args ...any) (any, error) {
	if len(args) < 1 {
		return nil, newError(CodeArgumentCount, "rand function expects no arguments")
	}

	rtype, ok := args[0].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "rand function expects a string argument")
	}

	n := 0
	if len(args) > 1 {
		n, ok = args[1].(int)
		if !ok {
			return nil, newError(CodeArgumentType, "rand function expects an int argument")
		}
	}

	if n > 0 {
		switch rtype {
		case "int":
			return rand.Intn(n), nil
		case "float64":
			return rand.Float64() * float64(n), nil
		}
	} else {
		switch rtype {
		case "int":
			return rand.Int(), nil
		case "float64":
			return rand.Float64(), nil
		}
	}

	return nil, newError(CodeArgumentValue, "rand function does not support type %q", rtype)
}

// Reduce Reduces an array to a single value.
func (bif bif) Reduce(ctx context.Context, args ...any) (any, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, newError(CodeArgumentCount, "reduce function expects two or three arguments: an array, a function, and an optional initial value")
	}

	array, ok := args[0].([]any)
	if !ok || len(array) == 0 {
		return nil, newError(CodeArgumentValue, "first argument to reduce must be a non-empty array")
	}

	var fun bifFunc
	switch arg := args[1].(type) {
	case string:
		fun, ok = bif[arg]
		if !ok {
			return nil, newErrorAt(CodeUnknownFunction, -1, arg, "function %s not supported", arg)
		}
	case bifFunc:
		fun = arg
	case func(context.Context, ...any) (any, error):
		fun = arg
	default:
		return nil, newError(CodeArgumentType, "second argument should be a function identifier or a function")
	}

	var accumulator any
	startIdx := 0
	if len(args) == 3 {
		// Use the third argument as the initial value if provided
		accumulator = args[2]
	} else {
		// Otherwise, use the first element of the array as the initial value
		accumulator = array[0]
		startIdx = 1 // Start reducing from the second element
	}

	for _, element := range array[startIdx:] {
		var err error
		in := accumulator
		accumulator, err = fun(ctx, in, element)
		if err != nil {
			return nil, err
		}
	}

	return accumulator, nil
}

// Reverse Reverses a string or array.
func (bif bif) Reverse(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "reverse function expects a single argument")
	}

	switch arg := args[0].(type) {
	case string:
		runes := []rune(arg)
		for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
			runes[i], runes[j] = runes[j], runes[i]
		}
		return string(runes), nil
	case []any:
		// Reverse a copy, the array can be a variable of the caller.
		reversed := make([]any, len(arg))
		for i, v := range arg {
			reversed[len(arg)-1-i] = v
		}
		return reversed, nil
	default:
		return nil, newError(CodeArgumentType, "reverse function expects a string or array argument")
	}
}

// Root Calculates the nth root of a number.
func (bif bif) Root(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "root function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return math.Pow(float64(a), 1/float64(b)), nil
		case float64:
			return math.Pow(float64(a), 1/b), nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return math.Pow(a, 1/float64(b)), nil
		case float64:
			return math.Pow(a, 1/b), nil
		}
	}

	return nil, unsupportedArguments("root", args)
}

// Round Rounds a number to the nearest integer.
func (bif bif) Round(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "round function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return arg, nil
	case float64:
		return int(math.Round(arg)), nil
	default:
		return nil, newError(CodeArgumentType, "round function expects a number argument")
	}
}

// Sha256 Calculates the SHA-256 hash of the input
func (bif bif) Sha256(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "sha256 function expects a single argument")
	}

	switch arg := args[0].(type) {
	case string:
		h := sha256.New()
		_, _ = io.WriteString(h, arg)
		return string(h.Sum(nil)), nil
	case int:
		h := sha256.New()
		_, _ = io.WriteString(h, fmt.Sprintf("%d", arg))
		return string(h.Sum(nil)), nil
	case float64:
		h := sha256.New()
		_, _ = io.WriteString(h, fmt.Sprintf("%f", arg))
		return string(h.Sum(nil)), nil
	default:
		return nil, newError(CodeArgumentType, "sha256 function expects a string argument")
	}
}

// Sha512 Calculates the SHA-512 hash of the input.
func (bif bif) Sha512(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "sha512 function expects a single argument")
	}

	switch arg := args[0].(type) {
	case string:
		h := sha512.New()
		_, _ = io.WriteString(h, arg)
		return string(h.Sum(nil)), nil
	case int:
		h := sha512.New()
		_, _ = io.WriteString(h, fmt.Sprintf("%d", arg))
		return string(h.Sum(nil)), nil
	case float64:
		h := sha512.New()
		_, _ = io.WriteString(h, fmt.Sprintf("%f", arg))
		return string(h.Sum(nil)), nil
	default:
		return nil, newError(CodeArgumentType, "sha512 function expects a string argument")
	}
}

// Shuffle Shuffles an array.
func (bif bif) Shuffle(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "shuffle function expects a single argument")
	}

	switch arg := args[0].(type) {
	case []any:
		shuffled := make([]any, len(arg))
		perm := rand.Perm(len(arg))
		for i, v := range perm {
			shuffled[v] = arg[i]
		}
		return shuffled, nil
	default:
		return nil, newError(CodeArgumentType, "shuffle function expects an array argument")
	}
}

// Sin Calculates the sine of an angle in radians.
func (bif bif) Sin(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "sin function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Sin(float64(arg)), nil
	case float64:
		return math.Sin(arg), nil
	default:
		return nil, newError(CodeArgumentType, "sin function expects a number argument")
	}
}

// Sinh Calculates the hyperbolic sine of a number.
func (bif bif) Sinh(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "sinh function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Sinh(float64(arg)), nil
	case float64:
		return math.Sinh(arg), nil
	default:
		return nil, newError(CodeArgumentType, "sinh function expects a number argument")
	}
}

// Slice Returns a portion of an array.
func (bif bif) Slice(ctx context.Context, args ...any) (any, error) {
	if len(args) != 3 {
		return nil, newError(CodeArgumentCount, "slice function expects exactly three arguments")
	}

	switch arg := args[0].(type) {
	case []any:
		start, ok := args[1].(int)
		if !ok {
			return nil, newError(CodeArgumentType, "slice function expects an int as the second argument")
		}

		end, ok := args[2].(int)
		if !ok {
			return nil, newError(CodeArgumentType, "slice function expects an int as the third argument")
		}

		if start < 0 || end > len(arg) || start > end {
			return nil, newError(CodeArgumentValue, "slice function range %d to %d is invalid for an array of length %d", start, end, len(arg))
		}

		return arg[start:end], nil
	default:
		return nil, newError(CodeArgumentType, "slice function expects an array argument")
	}
}

// Sort Sorts an array.
func (bif bif) Sort(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "sort function expects a single argument")
	}

	switch arg := args[0].(type) {
	case []any:
		if len(arg) == 0 {
			return []any{}, nil
		}

		var (
			ints    []int
			floats  []float64
			strings []string
		)
		for _, v := range arg {
			switch v := v.(type) {
			case int:
				ints = append(ints, v)
				floats = append(floats, float64(v))
			case float64:
				floats = append(floats, v)
			case string:
				strings = append(strings, v)
			}
		}

		// Integers mixed with floats are sorted as floats.
		switch len(arg) {
		case len(ints):
			sort.Ints(ints)
			return toArray(ints), nil
		case len(floats):
			sort.Float64s(floats)
			return toArray(floats), nil
		case len(strings):
			sort.Strings(strings)
			return toArray(strings), nil
		}
		return nil, newError(CodeArgumentType, "sort function expects an array of only numbers or only strings")
	default:
		return nil, newError(CodeArgumentType, "sort function expects an array argument")
	}
}

// StdDev Calculates the standard deviation of two or more numbers.
func (bif bif) StdDev(ctx context.Context, args ...any) (any, error) {
	args, err := listArguments("stddev", 1, args)
	if err != nil {
		return nil, err
	}

	var sum float64
	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			sum += float64(a)
		case float64:
			sum += a
		default:
			return nil, newError(CodeArgumentType, "stddev function expects number arguments")
		}
	}

	mean := sum / float64(len(args))

	var variance float64
	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			variance += math.Pow(float64(a)-mean, 2)
		case float64:
			variance += math.Pow(a-mean, 2)
		}
	}

	return math.Sqrt(variance / float64(len(args))), nil
}

// Sub Subtracts two numbers.
func (bif bif) Sub(ctx context.Context, args ...any) (any, error) {
	if len(args) != 2 {
		return nil, newError(CodeArgumentCount, "sub function expects exactly two arguments")
	}

	switch a := args[0].(type) {
	case int:
		switch b := args[1].(type) {
		case int:
			return a - b, nil
		case float64:
			return float64(a) - b, nil
		}
	case float64:
		switch b := args[1].(type) {
		case int:
			return a - float64(b), nil
		case float64:
			return a - b, nil
		}
	}
	return nil, unsupportedArguments("sub", args)
}

// Sqrt Calculates the square root of a number.
func (bif bif) Sqrt(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "time function expects a single argument")
	}

	switch arg := args[0].(type) {
	case float64:
		return math.Sqrt(arg), nil
	case int:
		return math.Sqrt(float64(arg)), nil
	default:
		return nil, newError(CodeArgumentType, "sqrt function expects a number argument")
	}
}

// Sum Returns the sum of two or more numbers.
func (bif bif) Sum(ctx context.Context, args ...any) (any, error) {
	if len(args) < 1 {
		return nil, newError(CodeArgumentCount, "sum function expects a single argument")
	}

	var sum float64

	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			sum += float64(a)
		case float64:
			sum += a
		case []any:
			if len(a) == 0 {
				continue
			}

			ssum, err := bif.Sum(ctx, a...)
			if err != nil {
				return nil, err
			}
			sum += ssum.(float64)
		default:
			return nil, newError(CodeArgumentType, "sum function expects number arguments")
		}
	}

	return sum, nil
}

// Unique Returns unique elements from an array.
func (bif bif) Unique(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "unique function expects a single argument")
	}

	switch arg := args[0].(type) {
	case []any:
		unique := make(map[any]bool)
		var result []any
		for _, a := range arg {
			if !reflect.ValueOf(a).Comparable() {
				return nil, newError(CodeArgumentType, "unique function does not support elements of type %T", a)
			}

			if !unique[a] {
				unique[a] = true
				result = append(result, a)
			}
		}
		return result, nil
	default:
		return nil, newError(CodeArgumentType, "unique function expects an array argument")
	}
}

// Tan Calculates the tangent of an angle in radians.
func (bif bif) Tan(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "tan function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Tan(float64(arg)), nil
	case float64:
		return math.Tan(arg), nil
	default:
		return nil, newError(CodeArgumentType, "tan function expects a number argument")
	}
}

// Tanh Calculates the hyperbolic tangent of a number.
func (bif bif) Tanh(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "tanh function expects a single argument")
	}

	switch arg := args[0].(type) {
	case int:
		return math.Tanh(float64(arg)), nil
	case float64:
		return math.Tanh(arg), nil
	default:
		return nil, newError(CodeArgumentType, "tanh function expects a number argument")
	}
}

// Time Parses a string into a time.
func (bif bif) Time(ctx context.Context, args ...any) (any, error) {
	if len(args) != 1 {
		return nil, newError(CodeArgumentCount, "time function expects a single argument")
	}

	st, ok := args[0].(string)
	if !ok {
		return nil, newError(CodeArgumentType, "time function expects a string argument")
	}

	t, err := time.Parse(time.TimeOnly, st)
	if err != nil {
		return nil, newError(CodeArgumentValue, "%w", err)
	}
	return t, nil
}

// Variance Calculates the variance of two or more numbers.
func (bif bif) Variance(ctx context.Context, args ...any) (any, error) {
	args, err := listArguments("variance", 2, args)
	if err != nil {
		return nil, err
	}

	var sum float64
	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			sum += float64(a)
		case float64:
			sum += a
		default:
			return nil, newError(CodeArgumentType, "variance function expects number arguments")
		}
	}

	mean := sum / float64(len(args))

	var variance float64
	for _, arg := range args {
		switch a := arg.(type) {
		case int:
			variance += math.Pow(float64(a)-mean, 2)
		case float64:
			variance += math.Pow(a-mean, 2)
		}
	}

	// Use len(args) - 1 for sample variance
	return variance / float64(len(args)-1), nil
}
