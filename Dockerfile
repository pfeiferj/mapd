FROM ubuntu:24.04
WORKDIR /usr/local/app

# Install the application dependencies
COPY scripts/install-ubuntu-deps.sh ./
RUN ./install-ubuntu-deps.sh

COPY go.mod ./
COPY go.sum ./
COPY Makefile ./
RUN make capnp-deps

COPY . /usr/local/app

RUN PATH="$(go env GOPATH)/bin:$PATH" make build

RUN mv build/mapd ./mapd
RUN mv scripts/* ./

CMD ["./docker_entry.sh"]
