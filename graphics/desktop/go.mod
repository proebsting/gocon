module gocon/graphics/desktop

go 1.24

require (
	github.com/go-gl/gl v0.0.0-20260331235117-4566fea9a276
	github.com/go-gl/glfw/v3.3/glfw v0.0.0-20260823155953-d41da22a9587
	gocon v0.0.0
	gocon/graphics v0.0.0
)

replace (
	gocon => ../../
	gocon/graphics => ../
)
