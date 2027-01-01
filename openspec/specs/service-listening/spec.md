# service-listening Specification

## Purpose
Keeps the services that Veritmo builds and starts (music, sound, video and 3D) closed to the network: they listen on this machine only, and open beyond it only when asked to and with a token.

## Requirements

### Requirement: A service listens on this machine only unless told otherwise
Every service of Veritmo (HeartMuLa, DiffRhythm2, LionCLAP, VideoVision, TripoSR, Stable Fast 3D, MuseTalk and any added later) SHALL listen on 127.0.0.1 unless the person names another address in its `<PREFIX>_HOST` variable, and saying the port SHALL not change the address.

#### Scenario: started with a port
- **WHEN** a service is started with only its port
- **THEN** it listens on 127.0.0.1 at that port

#### Scenario: another machine
- **WHEN** a service is started with `<PREFIX>_HOST=0.0.0.0` and a token
- **THEN** it listens on every interface and asks for the token

### Requirement: Beyond this machine a service needs a token
A service asked to listen on an address that is not this machine's loopback, with no token, SHALL not start, and SHALL say which variables to set.

#### Scenario: no token
- **WHEN** a service is started with `<PREFIX>_HOST=0.0.0.0` and no token
- **THEN** it ends with an error that names `<PREFIX>_HOST` and `<PREFIX>_TOKEN`, having listened on nothing

### Requirement: The server starts its services on this machine only
The server SHALL start every service listening on 127.0.0.1, whatever its own environment says.

#### Scenario: an inherited variable
- **WHEN** the server has `<PREFIX>_HOST=0.0.0.0` in its environment and starts that service
- **THEN** the service listens on 127.0.0.1

### Requirement: A service an earlier version left running is stopped
A service outlives the server, so the server SHALL, when it starts listening, stop every service that still runs and was started by a version that did not hold it to 127.0.0.1. The next use starts it again. It SHALL find them only through the record it keeps of what it started, never through a port, SHALL stop a process only when it can tell for certain that it is that service, and otherwise SHALL leave it running and warn, naming the process and the port.

#### Scenario: updating while a service runs
- **WHEN** the server starts and a service started by such a version still runs
- **THEN** that service is stopped

#### Scenario: restarting the same version
- **WHEN** the server starts and a service it had started held to 127.0.0.1 still runs
- **THEN** it is left running

#### Scenario: a program the server did not start
- **WHEN** the person runs a service by hand, or another program listens on the port of a recorded service
- **THEN** the server does not stop it

#### Scenario: it cannot be told
- **WHEN** a recorded process is running and the server cannot tell for certain that it is the service it started
- **THEN** the server leaves it running and warns, naming the process and the port
