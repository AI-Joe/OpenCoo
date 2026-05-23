# Baby Insight Monitoring Platform (BIMP)

## Scope Note

This PRD describes the full product vision for BIMP. Slice 1, which is the current implementation, explicitly excludes Raspberry Pi/device nodes, NATS, MQTT, Kafka, Next.js, Telegram, BlueBubbles, and running Hermes inside k3s. See `.omo/plans/baby-insight-monitoring-platform.md` for the exact slice 1 scope.

## Product Requirements Document (PRD)

Version: 0.1  
Date: 2026-05-21

## Overview

The Baby Insight Monitoring Platform (BIMP) is a local-first intelligent infant monitoring and tracking system built around Raspberry Pi sensor nodes, local multimodal inference, Hermes Agent orchestration, Ollama-hosted models, and a Kubernetes deployment on a Mac mini.

The system is intended to:
- Track feeds, diapers, sleep, and comfort states
- Detect discomfort-related events using audio/video
- Learn from parent feedback over time
- Generate alerts and reminders
- Maintain privacy through local-first processing

## Core Features

### Baby Tracking

Track:
- feeds
- diapers
- sleep
- fussiness
- interventions
- environmental conditions

### Reminder System

Support reminders for:
- feeds
- diaper checks
- follow-up interventions
- room temperature thresholds

### Event Detection

The Raspberry Pi node shall:
- capture motion/audio events
- segment short clips
- upload event payloads
- buffer locally during disconnects

### Multimodal Classification

Inference workers shall analyze:
- motion patterns
- facial expressions
- cry characteristics
- contextual history

### Parent Feedback Loop

Every alert should support:
- confirmation
- correction
- intervention logging
- outcome tracking

## Architecture

```text
Raspberry Pi
  ↓
NATS / MQTT
  ↓
Mac Mini k3s Cluster
  ├─ Hermes Agent
  ├─ Baby API
  ├─ Ollama
  ├─ Inference Workers
  ├─ Postgres
  ├─ MinIO
  └─ Notification Services
```

## Hermes Responsibilities

Hermes shall:
- summarize events
- correlate historical patterns
- generate parent-facing notifications
- maintain long-term memory
- collect parent feedback

Hermes shall NOT:
- directly access raw camera feeds
- possess unrestricted filesystem access
- control infrastructure unrestricted

## Local Model Runtime

Models hosted locally via Ollama:

| Purpose | Model |
|---|---|
| General reasoning | Hermes 3 |
| Vision analysis | Qwen2.5-VL |
| Audio transcription | Whisper |
| Lightweight reasoning | Qwen2.5 |

## Kubernetes Deployment

Recommended namespace:

```text
baby-agent
```

Sandboxing recommendations:
- read-only filesystem
- restricted network policies
- no privileged containers
- constrained tool access

## Notification Philosophy

The system should say:

> "This resembles prior gas-related discomfort events."

NOT:

> "Your baby has gas."

## Safety Model

Deterministic alerts SHALL handle:
- overheating
- disconnected sensors
- sustained crying
- prolonged offline state

LLMs SHALL:
- summarize
- contextualize
- prioritize
- learn behavioral patterns

LLMs SHALL NOT:
- make medical diagnoses
- override deterministic safety rules

## MVP Scope

Included:
- feed tracking
- diaper tracking
- reminders
- motion detection
- audio event detection
- local inference
- parent feedback
- Hermes orchestration
- local deployment

Excluded:
- medical diagnosis
- autonomous escalation
- cloud dependency
- advanced biometric sensing

## Guiding Principles

1. Local-first
2. Privacy-first
3. Human-in-the-loop learning
4. Assistive, not authoritative
5. Event-driven architecture
6. Deterministic safety layer
7. Modular extensibility
