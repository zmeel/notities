package markdown

func goLanguage() language {
	return language{
		lineComments: []string{"//"}, blockComment: [2]string{"/*", "*/"},
		strings: append(quotes(true), delimiter{"`", "`", true, false}),
		keywords: "break case chan const continue default defer else fallthrough for func go goto if import " +
			"interface map package range return select struct switch type var nil true false iota",
	}
}

func pythonLanguage() language {
	triple := []delimiter{{`"""`, `"""`, true, true}, {"'''", "'''", true, true}}
	return language{
		lineComments: []string{"#"}, strings: append(triple, quotes(true)...),
		keywords: "and as assert async await break case class continue def del elif else except finally for " +
			"from global if import in is lambda match nonlocal not or pass raise return try while with yield " +
			"None True False self",
	}
}

func jsLanguage() language {
	return language{
		lineComments: []string{"//"}, blockComment: [2]string{"/*", "*/"},
		strings: append(quotes(true), delimiter{"`", "`", true, true}),
		keywords: "async await break case catch class const continue debugger default delete do else enum " +
			"export extends finally for from function if implements import in instanceof interface let new of " +
			"return static super switch this throw try type typeof var void while yield null undefined true false",
	}
}

func shellLanguage() language {
	return language{
		lineComments: []string{"#"}, strings: quotes(false), shellLike: true, wordExtras: "-",
		keywords: "if then else elif fi for while until do done case esac in function return local export " +
			"select time",
	}
}

func dockerfileLanguage() language {
	return language{
		lineComments: []string{"#"}, strings: quotes(false), shellLike: true, wordExtras: "-",
		keywords: "FROM AS RUN COPY ADD CMD ENTRYPOINT ENV ARG WORKDIR USER EXPOSE VOLUME LABEL " +
			"HEALTHCHECK SHELL STOPSIGNAL ONBUILD",
	}
}

func jsonLanguage() language {
	return language{strings: quotes(true)[:1], keys: true, keywords: "true false null"}
}

func yamlLanguage() language {
	return language{
		lineComments: []string{"#"}, strings: quotes(false), keys: true, shellLike: true, wordExtras: "-./",
		keywords: "true false null yes no on off",
	}
}

func sqlLanguage() language {
	return language{
		lineComments: []string{"--"}, blockComment: [2]string{"/*", "*/"}, strings: quotes(false),
		ignoreCase: true,
		keywords: "select from where and or not insert into values update set delete create table index view " +
			"drop alter add column primary key foreign references unique null default join left right inner " +
			"outer on as order by group having limit offset distinct union all case when then else end begin " +
			"commit rollback transaction if exists is in like between pragma returning conflict replace " +
			"trigger integer text real blob",
	}
}
