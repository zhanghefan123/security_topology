package terminal

import (
	"reflect"

	"zhanghefan123/security_topology/modules/logger"
)

func PrintConfiguration(configuration interface{}) {
	reflectObj := reflect.ValueOf(configuration)
	for i := 0; i < reflectObj.NumField(); i++ {
		field := reflectObj.Type().Field(i)
		value := reflectObj.Field(i)
		logger.GetLogger("CONFIG").Debugf("%s: %+v", field.Name, value)
	}
}
