module example.com/a

go 1.99

require (
	example.com/nomod v1.0.0
	example.com/differs v1.1.0
	example.com/ok v1.2.0 // indirect
	example.com/outside v1.0.0
)

replace example.com/outside => ../../../outside
