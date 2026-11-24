# toncenter-action-type

Минимальный Go-проект без внешних зависимостей.

## Требования

Go 1.27.4 или новее и GNU Make.

## Запуск

```sh
make run
```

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
