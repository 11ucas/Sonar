# CodeMirror 6 vendor bundle

`sonar-codemirror.js` is a prebuilt IIFE bundle exposing `window.SonarCodeMirror.create`.
It is lazy-loaded by `sonar-edit.js` the first time a user enters edit mode.

Built with esbuild 0.28.2 (minified, es2020, legal comments omitted) from `source.js` and:

- codemirror 6.0.2 / @codemirror/{state,view,language,commands,search,autocomplete}
- @codemirror/lang-{javascript,json,markdown,python,go,rust,java,cpp,css,html,xml,sql,yaml,php}
- @codemirror/legacy-modes 6.5.5 (shell, powershell, ruby, perl, lua, r, swift, cmake, dockerfile, groovy, nginx, properties, protobuf, toml, diff)
- @lezer/highlight

Rebuild example:

```bash
npm install
npx esbuild source.js --bundle --minify --format=iife --target=es2020 \
  --outfile=sonar-codemirror.js --legal-comments=none
```

All packages are MIT licensed. `sonar-edit.js` provides the shared lazy loader, blocked-reason labels, and save-conflict dialog used by the built-in code/JSON/Markdown plugins.
