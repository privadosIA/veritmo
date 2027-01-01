# install-benchmark Specification

## Purpose
An optional measurement of the machine offered after installation, run only when the person asks. It says what it will do, can be cancelled, and keeps its results on the machine.

## Requirements

### Requirement: The benchmark is optional and never starts by itself

After an install, and from the management screen, the page SHALL offer to measure what was installed, as an offer that runs nothing until the person opens it and starts a test and that is left aside by doing nothing, and SHALL NOT run it unless the person chose to, on any later start or without asking.

#### Scenario: Skipping
- **WHEN** the person closes the install without choosing the benchmark
- **THEN** nothing was run and nothing was written for it

### Requirement: It says what it will do and can be cancelled

Before starting, the page SHALL list the tests, an estimate of how long they take and that the card and the processor will be busy; cancelling SHALL end the running test and keep the results already measured, and the person SHALL be able to cancel the whole run or one test only, after which the run goes on with the next.

#### Scenario: Cancelling
- **WHEN** the person cancels during the third of four tests
- **THEN** the running test ends and the first two results are kept on the page; no report file is written until every test has a good result

### Requirement: The report stays on the machine

The results SHALL be shown on the page as they come. Once every test that can be made (the optional ones apart) has a good result, from one run or several of the same session, they SHALL be written to a file in the install folder together with the machine report. The program SHALL NOT send them anywhere.

#### Scenario: No traffic
- **WHEN** the benchmark runs
- **THEN** the page and the program make no request to an address outside this machine for it
