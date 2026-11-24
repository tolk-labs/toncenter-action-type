# toncenter-action-type

Генерирует JSON Schema полных Actions из локального `ton-indexer`:
общие поля, конкретное значение `type` и соответствующий `details`.

## Структура

- `main.go` — точка входа.
- `internal/app/run.go` — аргументы командной строки и вывод.
- `internal/actions/actions.go` — получение названий Actions из `ton-indexer`.
- `internal/actions/details.go` — определение типа `details` через `ParseRawAction`.
- `internal/actions/schema.go` — генерация JSON Schema через `invopop/jsonschema`.
- `internal/actions/common.go` — общая оболочка `Action`.

## Требования

Go 1.27.4 или новее и GNU Make.

Модуль `ton-index-go` подключён через `replace` в `go.mod` к
`../../toncenter/ton-indexer/ton-index-go`. При другом расположении
репозитория нужно изменить этот путь.

## Запуск

```sh
make run
```

Или напрямую:

```sh
go run .
```

Создаётся каталог `schemas/` и по одному файлу `<action>.schema.json`:

```text
schemas/
  common.schema.json
  jetton_transfer.schema.json
  ton_transfer.schema.json
  unknown.schema.json
  ...
```

Другой каталог можно указать флагом `-output`:

```sh
go run . -output /path/to/schemas
```

Повторный запуск перезаписывает соответствующие файлы схем. В текущей
версии создаются 94 файла Actions и `common.schema.json` с общими определениями.
`coffee_mev_protect_failed_swap` объявлен
в списке типов, но не поддерживается парсером: он пропускается с сообщением
в stderr. `unknown` поддерживается; его `details` — пустой объект.

## JSON Schema

Программа передаёт все ключи `models.ActionTypeShortcuts` в
`ExpandActionTypeShortcuts`, которая раскрывает группы и версии и убирает
дубли. Обрабатываются все группы, включая те, которые не входят в `latest`.
Для каждого названия вызывается `ParseRawAction` с `RawAction{Type: name}`.
Через reflection определяется тип полученного `details`.

Используется JSON Schema Draft 2020-12. Библиотека `invopop/jsonschema`
извлекает поля, JSON-имена, вложенные структуры и обязательность полей.
`omitempty` исключает поле из `required`. Указатели, срезы и карты допускают
`null`, в том числе у необязательных полей. Для типов TON с собственным
`MarshalJSON` учитывается JSON-представление: например, `finality` и поля
`lt` передаются строками.

Общие поля берутся из `models.Action` и сохраняются как `ActionBase`
в `$defs` файла `common.schema.json`. Каждый Action ссылается на базу через
`allOf`, добавляет `type` с конкретным `const` и свой `details`. Неизвестные
поля полного объекта запрещены через `unevaluatedProperties: false`.
Схемы используют относительные ссылки: файлы нужно хранить рядом с
`common.schema.json`.

Примитивные типы описываются непосредственно у полей. `OpcodeType` в v1.3
сериализуется строкой, поэтому числовой вариант для него не допускается.

Генерация использует основной вариант для пустого `RawAction`, заполненного
только названием. Другие варианты, зависящие от данных, пока не извлекаются:
например, `jetton_swap` для Tonco и DeDust v2 использует другой тип `details`.

## Следующий шаг

Автоматически выделять общие именованные типы из полного набора типов,
достижимых из `Action` и всех вариантов `details`, включая вложенные структуры,
контейнеры и интерфейсы. Имена должны выводиться из исходных Go-типов.
Для случаев, которые нельзя вывести автоматически (например, произвольный
`MarshalJSON`), нужен полный явный список правил с проверкой покрытия.
Неизвестные случаи должны выявляться проверкой, а не получать предполагаемый тип.
Также нужно уточнить nullable-поля с учётом `omitempty` и контекста сериализации.

## Сборка

```sh
make build
./bin/toncenter-action-type
```

Команда `make` без аргументов также собирает проект.

## Проверка

```sh
make check
```

Для отдельных проверок: `make test` и `make vet`.

`make fmt` форматирует код, а `make clean` удаляет собранный бинарный файл.

## Лицензия

Проект распространяется под лицензией [MIT](LICENSE).
