package service

import (
	"errors"
	"reflect"
	"strings"

	"github.com/go-playground/locales/en"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	"github.com/go-playground/validator/v10/non-standard/validators"
	entranslations "github.com/go-playground/validator/v10/translations/en"
)

var validate, translator = newValidator()

func newValidator() (*validator.Validate, ut.Translator) {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Report fields the way API clients spell them: Name as "name".
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		return strings.ToLower(f.Name[:1]) + f.Name[1:]
	})

	english := en.New()
	tr, _ := ut.New(english, english).GetTranslator(english.Locale())
	must(entranslations.RegisterDefaultTranslations(v, tr))

	addRule(v, tr, "notblank", "{0} must not be blank", validators.NotBlank)
	// Postgres text columns cannot store NUL.
	addRule(v, tr, "nonul", "{0} must not contain NUL characters", func(fl validator.FieldLevel) bool {
		return !strings.ContainsRune(fl.Field().String(), 0)
	})
	return v, tr
}

// addRule registers a custom rule and its message, where {0} is the field.
func addRule(v *validator.Validate, tr ut.Translator, tag, message string, rule validator.Func) {
	must(v.RegisterValidation(tag, rule))
	must(v.RegisterTranslation(tag, tr,
		func(tr ut.Translator) error { return tr.Add(tag, message, false) },
		func(tr ut.Translator, fe validator.FieldError) string {
			text, err := tr.T(tag, fe.Field())
			if err != nil {
				return fe.Error()
			}
			return text
		}))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// check applies the validate tags of an input struct.
func check(input any) error {
	err := validate.Struct(input)
	var invalid validator.ValidationErrors
	if !errors.As(err, &invalid) {
		return err
	}
	fields := make([]FieldError, len(invalid))
	for i, fe := range invalid {
		fields[i] = FieldError{Field: fe.Field(), Message: describe(fe)}
	}
	return &ValidationError{Fields: fields}
}

func describe(fe validator.FieldError) string {
	message := fe.Translate(translator)
	if message == fe.Error() { // no translation: this text names internal tags
		return fe.Field() + " is invalid"
	}
	return message
}
