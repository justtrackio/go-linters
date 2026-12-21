package orders

import (
	web "net/http"

	"testlintdata/transportisolation/internal/model/api"
)

func Run(req *web.Request) {} // want "http.Request"

func Fetch(client *web.Client, input api.Request) (web.Header, error) {
	req, err := web.NewRequest(web.MethodGet, input.URL, nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode == web.StatusOK {
		return response.Header, nil
	}

	return response.Request.Header, nil
}
