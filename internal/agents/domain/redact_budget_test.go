package domain

import (
	"strings"
	"testing"
)

var recipeAndProseHideForms = []string{
	"\t@curl -u a:@S x",
	"\t-curl -u a:@S x",
	"\t@-curl -u a:@S x",
	"\t+mysql -p@S db",
	"all:\n\t@docker login -p @S r",
	"Command:curl -u a:@S",
	"cmd=curl -u a:@S https://x",
	"cmd=/usr/bin/mysql -p@S",
	"you can curl localhost -u a:@S",
	"you can curl localhost --user a:@S",
	"please run mysql mydb -p@S",
}

var recipeAndProseKeepForms = []string{
	"docker pull repo/mysql:8 -p x",
	"docker run mysql:8 -p 3306:3306",
	"https://host:mysql -port",
	"me@mysql -print",
	"--name=mysql -p3306abc",
	"run mysql mydb -port",
	"you can curl localhost -u admin",
	"the mysql dump -parallel",
}

func TestRecipeColonAndProseValuesAreRead(t *testing.T) {
	for _, form := range recipeAndProseHideForms {
		assertRedactCases(t, []redactCase{readerHide(form)})
	}
	for _, form := range recipeAndProseKeepForms {
		assertRedactCases(t, []redactCase{{name: form, input: form}})
	}
}

func TestExhaustedReadingBudgetHidesTheRest(t *testing.T) {
	for _, unit := range []string{"curl $(", `curl "$(a "$(`, `"curl" `} {
		text := strings.Repeat(unit, 4000) + " -u a:" + readerSecret
		if got := Redact(text); strings.Contains(got, readerSecret) {
			t.Errorf("secret visible after %q repeated", unit)
		}
	}
}
