# install-benchmark Specification

## Purpose
TBD - created by archiving change add-install-benchmark. Update Purpose after archive.

## Requirements

### Requirement: The benchmark is optional and never starts by itself

After an install the page SHALL offer to measure what was installed, unchecked by default, skippable in one click, and SHALL NOT run it unless the person chose to, on any later start or without asking.

#### Scenario: Skipping
- **WHEN** the person closes the install without choosing the benchmark
- **THEN** nothing was run and nothing was written for it

### Requirement: It says what it will do and can be cancelled

Before starting, the page SHALL list the tests, an estimate of how long they take and that the card and the processor will be busy; cancelling SHALL end the running test and keep the results already measured.

#### Scenario: Cancelling
- **WHEN** the person cancels during the third of four tests
- **THEN** the running test ends and the report keeps the first two

### Requirement: The report stays on the machine

The results SHALL be written to a file in the install folder and shown on the page, together with the machine report, and the program SHALL NOT send them anywhere.

#### Scenario: No traffic
- **WHEN** the benchmark runs
- **THEN** the page and the program make no request to an address outside this machine for it
