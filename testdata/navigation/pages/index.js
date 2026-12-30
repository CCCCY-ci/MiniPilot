Page({data:{count:0,name:""},edit:function(e){this.setData({name:e.detail.value})},add:function(){console.log("MiniPilot click");this.setData({count:this.data.count+1})}})
