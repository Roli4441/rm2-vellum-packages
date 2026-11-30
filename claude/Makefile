.PHONY: test rm pc preview vellum clean

test:
	cd backend && go test ./...

rm:
	./build.sh

pc:
	./build.sh pc

preview:
	./dev/preview.sh

# Builds and installs the Vellum package on the tablet (ssh host: remarkable).
vellum: rm
	./vellum/install.sh

clean:
	rm -rf dist dev/preview/shots
