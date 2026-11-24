# toncenter-action-type

Выводит названия Actions из локального репозитория `ton-indexer`.

## Структура

- `main.go` — точка входа и вывод списка.
- `internal/actions/actions.go` — получение названий Actions из `ton-indexer`.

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

Программа импортирует пакет `models` из `ton-index-go` и передаёт все ключи
`ActionTypeShortcuts` в `ExpandActionTypeShortcuts`. Эта функция раскрывает
группы и версии и убирает дубли. Результат сортируется по алфавиту:
один Action на строку.

Выводятся Actions из всех групп, включая те, которые не входят в `latest`.
Это список объявленных названий; наличие обработки каждого Action здесь
пока не проверяется. Поля и типы Actions пока не извлекаются.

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
