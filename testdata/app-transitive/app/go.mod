module example.com/app

go 1.22

require example.com/toplib v1.0.0

require example.com/baselib v1.0.0 // indirect

replace example.com/toplib => ../toplib

replace example.com/baselib => ../baselib
