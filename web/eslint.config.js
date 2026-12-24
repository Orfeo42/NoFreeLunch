import js from "@eslint/js";
import i18next from "eslint-plugin-i18next";
import reactHooks from "eslint-plugin-react-hooks";
import reactRefresh from "eslint-plugin-react-refresh";
import globals from "globals";
import tseslint from "typescript-eslint";

const TEXT_PROPERTIES =
  "/^(title|label|placeholder|description|message|text|emptyText|confirmLabel|header|footer)$/";
const TEXT_PROPERTY = `Property:matches([key.name=${TEXT_PROPERTIES}], [key.value=${TEXT_PROPERTIES}])`;
const TITLE_CALL = "CallExpression[callee.name='useDocumentTitle']";
const UNTRANSLATED_TEMPLATE =
  ":not(:has(CallExpression:matches([callee.name='t'], [callee.property.name='t'])))";
const UNTRANSLATED_MESSAGE = "User-visible text must come from a translation.";

export default tseslint.config(
  { ignores: ["dist/**", "node_modules/**", "src/api/schema.d.ts"] },
  js.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  {
    files: ["**/*.{ts,tsx}"],
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        project: ["./tsconfig.app.json", "./tsconfig.node.json"],
        tsconfigRootDir: import.meta.dirname,
      },
    },
    plugins: { "react-hooks": reactHooks, "react-refresh": reactRefresh },
    rules: {
      ...reactHooks.configs.recommended.rules,
      "react-refresh/only-export-components": "error",
      "@typescript-eslint/explicit-module-boundary-types": "error",
    },
  },
  {
    files: ["src/**/*.tsx"],
    ignores: ["src/**/*.test.tsx", "src/dev/**"],
    plugins: { i18next },
    rules: {
      "i18next/no-literal-string": [
        "error",
        {
          mode: "jsx-only",
          "jsx-attributes": {
            include: [
              "title",
              "label",
              "placeholder",
              "aria-label",
              "alt",
              "message",
              "description",
              "text",
              "emptyText",
              "confirmLabel",
            ],
          },
        },
      ],
    },
  },
  {
    files: ["src/**/*.{ts,tsx}"],
    ignores: ["src/**/*.test.{ts,tsx}", "src/dev/**", "src/i18n/**", "src/api/schema.d.ts"],
    rules: {
      "no-restricted-syntax": [
        "error",
        ...[
          `${TEXT_PROPERTY} > Literal.value[value=/\\S/]`,
          `${TEXT_PROPERTY} > TemplateLiteral.value${UNTRANSLATED_TEMPLATE}`,
          `${TITLE_CALL} > Literal.arguments:first-child`,
          `${TITLE_CALL} > TemplateLiteral.arguments:first-child${UNTRANSLATED_TEMPLATE}`,
        ].map((selector) => ({ selector, message: UNTRANSLATED_MESSAGE })),
      ],
    },
  },
  {
    files: ["eslint.config.js", "postcss.config.js"],
    ...tseslint.configs.disableTypeChecked,
  },
);
