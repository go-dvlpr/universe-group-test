SHELL := /bin/sh

MAKEFILE_DIR := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))
COMPOSE ?= docker compose
COMPOSE_FILE ?= $(MAKEFILE_DIR)docker-compose.yml
PROJECT_NAME ?= deployment
SERVICE ?=

COMPOSE_CMD := $(COMPOSE) -p $(PROJECT_NAME) -f $(COMPOSE_FILE)

.DEFAULT_GOAL := help

.PHONY: help config services ps up up-service down stop restart logs build rebuild rebuild-all \
	rebuild-products rebuild-notifications migrate clean require-service

help:
	@printf '%s\n' 'Usage:'
	@printf '  %-36s %s\n' 'make up' 'Build and start the full stack in Docker'
	@printf '  %-36s %s\n' 'make down' 'Stop and remove stack containers'
	@printf '  %-36s %s\n' 'make stop' 'Stop stack containers without removing them'
	@printf '  %-36s %s\n' 'make restart' 'Restart the full stack'
	@printf '  %-36s %s\n' 'make logs [SERVICE=products]' 'Follow logs for all services or one service'
	@printf '  %-36s %s\n' 'make ps' 'Show stack container status'
	@printf '  %-36s %s\n' 'make config' 'Validate and render docker compose config'
	@printf '  %-36s %s\n' 'make services' 'List compose service names'
	@printf '  %-36s %s\n' 'make build [SERVICE=products]' 'Build all services or one service'
	@printf '  %-36s %s\n' 'make rebuild SERVICE=products' 'No-cache rebuild and recreate one service'
	@printf '  %-36s %s\n' 'make rebuild-products' 'Shortcut for products rebuild'
	@printf '  %-36s %s\n' 'make rebuild-notifications' 'Shortcut for notifications rebuild'
	@printf '  %-36s %s\n' 'make migrate' 'Run product migrations'
	@printf '  %-36s %s\n' 'make clean' 'Stop stack and remove volumes/orphans'

config:
	$(COMPOSE_CMD) config

services:
	$(COMPOSE_CMD) config --services

ps:
	$(COMPOSE_CMD) ps

up:
	$(COMPOSE_CMD) up -d --build

up-service: require-service
	$(COMPOSE_CMD) up -d --build $(SERVICE)

down:
	$(COMPOSE_CMD) down --remove-orphans

stop:
	$(COMPOSE_CMD) stop

restart: down up

logs:
	$(COMPOSE_CMD) logs -f $(SERVICE)

build:
	$(COMPOSE_CMD) build $(SERVICE)

rebuild: require-service
	$(COMPOSE_CMD) build --no-cache $(SERVICE)
	$(COMPOSE_CMD) up -d --force-recreate --no-deps $(SERVICE)

rebuild-all:
	$(COMPOSE_CMD) build --no-cache
	$(COMPOSE_CMD) up -d --force-recreate

rebuild-products:
	$(MAKE) rebuild SERVICE=products

rebuild-notifications:
	$(MAKE) rebuild SERVICE=notifications

migrate:
	$(COMPOSE_CMD) run --rm products-migrate

clean:
	$(COMPOSE_CMD) down -v --remove-orphans

require-service:
	@if [ -z "$(SERVICE)" ]; then \
		printf '%s\n' 'SERVICE is required, for example: make rebuild SERVICE=products'; \
		exit 2; \
	fi
